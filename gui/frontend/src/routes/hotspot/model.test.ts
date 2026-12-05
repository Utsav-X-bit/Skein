import { describe, expect, it } from "vitest";
import { formatApprovals, parseApprovals } from "./model";

describe("hotspot approvals", () => {
  it("preserves explicit peer and subnet pairs, with blank lines allowed", () => {
    const routes = parseApprovals("\n ABCDEF0123456789 192.168.137.0/24\n\n");
    expect(routes).toEqual([{ peer: "abcdef0123456789", prefix: "192.168.137.0/24" }]);
    expect(parseApprovals(formatApprovals(routes))).toEqual(routes);
  });
  it("allows revoking all approvals", () => expect(parseApprovals("\n")).toEqual([]));
  it("rejects ambiguous lines and bounds input", () => {
    for (const line of ["192.168.137.0/24", "abcdef0123456789 192.168.137.0/24 extra", "peer 192.168.137.0/24", "abcdef0123456789 ::/0"]) expect(() => parseApprovals(line)).toThrow();
    expect(() => parseApprovals(Array(9).fill("abcdef0123456789 192.168.137.0/24").join("\n"))).toThrow();
  });
});
