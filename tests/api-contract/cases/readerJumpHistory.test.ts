import { expect, it } from "vitest";
import { expectErrorShape, expectJsonResponse, requestJson } from "../harness/apiClient";

it("returns a scoped reader jump history", async () => {
  const missing = await requestJson("/api/reader/jump-history");
  expectJsonResponse(missing, 400);
  expectErrorShape(missing.json);

  const empty = await requestJson("/api/reader/jump-history?novelId=nonexistent-contract-fixture");
  expectJsonResponse(empty);
  expect(empty.json).toEqual({ entries: [] });
});
