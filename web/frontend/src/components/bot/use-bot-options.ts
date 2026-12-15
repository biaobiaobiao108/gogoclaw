import { useCallback, useEffect, useState } from "react"

import { getModels, type ModelInfo } from "@/api/models"
import { getSkills, type SkillSupportItem } from "@/api/skills"
import { getTools, type ToolSupportItem } from "@/api/tools"

export function useBotOptions() {
  const [models, setModels] = useState<ModelInfo[]>([])
  const [defaultModelName, setDefaultModelName] = useState("")
  const [tools, setTools] = useState<ToolSupportItem[]>([])
  const [skills, setSkills] = useState<SkillSupportItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)

  const load = useCallback(() => {
    setLoading(true)
    setError(false)
    void Promise.all([getModels(), getTools(), getSkills()])
      .then(([modelResponse, toolResponse, skillResponse]) => {
        setModels(modelResponse.models)
        setDefaultModelName(modelResponse.default_model || "")
        setTools(toolResponse.tools)
        setSkills(skillResponse.skills)
      })
      .catch(() => setError(true))
      .finally(() => setLoading(false))
  }, [])

  useEffect(load, [load])

  return {
    models,
    defaultModelName,
    tools,
    skills,
    loading,
    error,
    reload: load,
  }
}
