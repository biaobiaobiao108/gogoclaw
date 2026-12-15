package discord

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/bwmarrin/discordgo"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/channels"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
)

func (c *DiscordChannel) Send(ctx context.Context, msg bus.OutboundMessage) ([]string, error) {
	if !c.IsRunning() {
		return nil, channels.ErrNotRunning
	}

	channelID := msg.ChatID
	if channelID == "" {
		return nil, fmt.Errorf("channel ID is empty: %w", channels.ErrSendFailed)
	}

	if len([]rune(msg.Content)) == 0 {
		return nil, nil
	}

	isToolFeedback := outboundMessageIsToolFeedback(msg)
	if isToolFeedback {
		if msgID, handled, err := c.progress.Update(ctx, channelID, msg.Content); handled {
			if err != nil {
				return nil, err
			}
			return []string{msgID}, nil
		}
	}
	trackedMsgID, hasTrackedMsg := c.currentToolFeedbackMessage(channelID)
	tracked := msg.Context.Raw[bus.MetadataPlatformDelivery] != ""
	if !tracked {
		c.maybeStartTTS(channelID, msg.Content, isToolFeedback)
		if msgIDs, handled := c.FinalizeToolFeedbackMessage(ctx, msg); handled {
			return msgIDs, nil
		}
	}

	content := msg.Content
	if isToolFeedback {
		content = channels.InitialAnimatedToolFeedbackContent(msg.Content)
	}
	msgID, err := c.sendChunk(
		ctx,
		channelID,
		content,
		msg.ReplyToMessageID,
		channels.StableNumericID(msg.ID, "text"),
	)
	if err != nil {
		return nil, err
	}
	if tracked {
		c.maybeStartTTS(channelID, msg.Content, isToolFeedback)
	}
	if isToolFeedback {
		c.RecordToolFeedbackMessage(channelID, msgID, msg.Content)
	} else if hasTrackedMsg {
		c.dismissTrackedToolFeedbackMessage(ctx, channelID, trackedMsgID)
	}
	return []string{msgID}, nil
}

func (c *DiscordChannel) maybeStartTTS(channelID, content string, isToolFeedback bool) {
	if c.tts == nil || isToolFeedback {
		return
	}

	voiceFn := c.ttsVoiceFn
	if voiceFn == nil {
		voiceFn = c.voiceConnectionForTTS
	}
	vc, ok := voiceFn(channelID)
	if !ok || vc == nil {
		return
	}

	// Cancel any previous TTS playback.
	c.ttsMu.Lock()
	if c.cancelTTS != nil {
		c.cancelTTS()
	}
	ttsCtx, ttsCancel := context.WithCancel(c.ctx)
	c.ttsPlayID++
	playID := c.ttsPlayID
	c.cancelTTS = ttsCancel
	playFn := c.playTTSFn
	c.ttsMu.Unlock()

	if playFn == nil {
		playFn = c.playTTS
	}
	go playFn(ttsCtx, vc, content, playID)
}

func (c *DiscordChannel) voiceConnectionForTTS(channelID string) (*discordgo.VoiceConnection, bool) {
	if c.session == nil || c.session.State == nil {
		return nil, false
	}

	ch, err := c.session.State.Channel(channelID)
	if err != nil || ch == nil || ch.GuildID == "" {
		return nil, false
	}

	vc, ok := c.session.VoiceConnections[ch.GuildID]
	if !ok || vc == nil {
		return nil, false
	}
	return vc, true
}

// SendMedia implements the channels.MediaSender interface.
func (c *DiscordChannel) SendMedia(ctx context.Context, msg bus.OutboundMediaMessage) ([]string, error) {
	if !c.IsRunning() {
		return nil, channels.ErrNotRunning
	}

	channelID := msg.ChatID
	if channelID == "" {
		return nil, fmt.Errorf("channel ID is empty")
	}
	trackedMsgID, hasTrackedMsg := c.currentToolFeedbackMessage(channelID)

	store := c.GetMediaStore()
	if store == nil {
		return nil, fmt.Errorf("no media store available: %w", channels.ErrSendFailed)
	}

	// Collect all files into a single ChannelMessageSendComplex call
	files := make([]*discordgo.File, 0, len(msg.Parts))
	var caption string

	for _, part := range msg.Parts {
		localPath, err := store.Resolve(part.Ref)
		if err != nil {
			logger.ErrorCF("discord", "Failed to resolve media ref", map[string]any{
				"ref":   part.Ref,
				"error": err.Error(),
			})
			continue
		}

		file, err := os.Open(localPath)
		if err != nil {
			logger.ErrorCF("discord", "Failed to open media file", map[string]any{
				"path":  localPath,
				"error": err.Error(),
			})
			continue
		}
		// Note: discordgo reads from the Reader and we can't close it before send

		filename := part.Filename
		if filename == "" {
			filename = "file"
		}

		files = append(files, &discordgo.File{
			Name:        filename,
			ContentType: part.ContentType,
			Reader:      file,
		})

		if part.Caption != "" && caption == "" {
			caption = part.Caption
		}
	}

	if len(files) == 0 {
		return nil, nil
	}

	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	type mediaResult struct {
		id  string
		err error
	}
	done := make(chan mediaResult, 1)
	go func() {
		payload := map[string]any{
			"content":       caption,
			"nonce":         channels.StableNumericID(msg.ID, "media"),
			"enforce_nonce": true,
		}
		contentType, body, encodeErr := discordgo.MultipartBodyWithJSON(payload, files)
		if encodeErr != nil {
			done <- mediaResult{err: encodeErr}
			return
		}
		endpoint := discordgo.EndpointChannelMessages(channelID)
		response, err := c.session.RequestRaw(
			"POST",
			endpoint,
			contentType,
			body,
			endpoint,
			0,
		)
		if err == nil {
			var sentMsg discordgo.Message
			if err = json.Unmarshal(response, &sentMsg); err == nil {
				done <- mediaResult{id: sentMsg.ID}
				return
			}
		}
		if err != nil {
			done <- mediaResult{err: err}
			return
		}
		done <- mediaResult{err: fmt.Errorf("decode Discord media response")}
	}()

	select {
	case r := <-done:
		// Close all file readers
		for _, f := range files {
			if closer, ok := f.Reader.(*os.File); ok {
				closer.Close()
			}
		}
		if r.err != nil {
			return nil, fmt.Errorf("discord send media: %w", channels.ErrTemporary)
		}
		if hasTrackedMsg {
			c.dismissTrackedToolFeedbackMessage(ctx, channelID, trackedMsgID)
		}
		return []string{r.id}, nil
	case <-sendCtx.Done():
		// Close all file readers
		for _, f := range files {
			if closer, ok := f.Reader.(*os.File); ok {
				closer.Close()
			}
		}
		return nil, fmt.Errorf("discord send media: %w: %v", channels.ErrTemporary, sendCtx.Err())
	}
}
