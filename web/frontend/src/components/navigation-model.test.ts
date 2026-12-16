import { describe, expect, test } from "bun:test"

import {
  isPrimaryRouteActive,
  isSecondaryRouteActive,
  sectionForPath,
} from "./navigation-model"

const primaryRoutes = [
  "/chat",
  "/sessions",
  "/runtime",
  "/agent/tools",
  "/settings",
]

describe("navigation model", () => {
  test("matches exactly one primary route for every workspace path", () => {
    for (const path of [
      "/chat",
      "/sessions",
      "/runtime",
      "/logs",
      "/usage",
      "/agent/tools",
      "/agent/skills",
      "/agent/hub",
      "/settings",
      "/models",
      "/channels",
      "/channels/telegram",
      "/config",
      "/config/raw",
    ]) {
      const active = primaryRoutes.filter((to) =>
        isPrimaryRouteActive(path, to),
      )
      expect(active, path).toHaveLength(1)
    }
  })

  test("General is active only on its own route", () => {
    expect(isSecondaryRouteActive("/settings", "/settings")).toBe(true)
    for (const path of [
      "/models",
      "/channels",
      "/channels/telegram",
      "/config",
      "/config/raw",
    ]) {
      expect(isSecondaryRouteActive(path, "/settings"), path).toBe(false)
    }
  })

  test("Channels and system config keep their own sections active", () => {
    expect(isSecondaryRouteActive("/channels", "/channels")).toBe(true)
    expect(isSecondaryRouteActive("/channels/telegram", "/channels")).toBe(true)
    expect(isSecondaryRouteActive("/config/raw", "/config")).toBe(true)
    expect(sectionForPath("/channels/telegram")).toBe("settings")
    expect(sectionForPath("/logs")).toBe("runs")
    expect(sectionForPath("/agent/hub")).toBe("capabilities")
    expect(sectionForPath("/chat")).toBeNull()
  })
})
