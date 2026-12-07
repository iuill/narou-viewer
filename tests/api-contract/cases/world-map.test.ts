import { describe, expect, it } from "vitest";
import { REQUIRE_CONTRACT_FIXTURE, expectJsonResponse, requestJson } from "../harness/apiClient";

describe("world map contract", () => {
  it("defaults to the previous episode and accepts the explicitly included current episode", async () => {
    const library = await requestJson<{ novels: { novelId: string; title: string }[] }>("/api/library/novels");
    expectJsonResponse(library);
    const fixture = library.json.novels.find((novel) => novel.title === "E2E ケースD 本文操作");
    if (REQUIRE_CONTRACT_FIXTURE) expect(fixture).toBeDefined();
    if (!fixture) return;

    const path = `/api/library/novels/${encodeURIComponent(fixture.novelId)}/world-maps`;
    const previous = await requestJson(`${path}/preview?currentEpisodeIndex=2`);
    expectJsonResponse(previous);
    expect(previous.json).toMatchObject({ boundaryEpisodeIndex: "1", boundaryEpisodeNumber: 1, toolLimit: 20 });
    const current = await requestJson(`${path}/preview?currentEpisodeIndex=2&spoilerBoundaryEpisodeIndex=2&includeImageCost=false`);
    expectJsonResponse(current);
    expect(current.json).toMatchObject({ boundaryEpisodeIndex: "2", boundaryEpisodeNumber: 2 });
    expect(current.json).not.toHaveProperty("imageCostMinUsd");
    expectJsonResponse(await requestJson(`${path}/image-pricing`));
    const history = await requestJson(`${path}/sessions`);
    expectJsonResponse(history);
    expect(history.json).toEqual({ sessions: expect.any(Array) });
  });
});
