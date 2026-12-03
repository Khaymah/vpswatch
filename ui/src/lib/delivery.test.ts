import { describe, expect, it } from "vitest";
import { deliveryHint } from "./delivery";

describe("deliveryHint", () => {
  it("turns sender errors into a sentence key", () => {
    expect(deliveryHint("the service answered HTTP 404")).toBe("channel.fail.gone");
    expect(deliveryHint("status 404")).toBe("channel.fail.gone");
    expect(deliveryHint("the service answered HTTP 401")).toBe("channel.fail.denied");
    expect(deliveryHint("the service answered HTTP 403")).toBe("channel.fail.denied");
    expect(deliveryHint("the service answered HTTP 400")).toBe("channel.fail.rejected");
    expect(deliveryHint("the service answered HTTP 429")).toBe("channel.fail.busy");
    expect(deliveryHint("the service answered HTTP 502")).toBe("channel.fail.service");
    expect(deliveryHint("timed out")).toBe("channel.fail.network");
    expect(deliveryHint("could not connect")).toBe("channel.fail.network");
    expect(deliveryHint("netguard: the address is not on the public internet")).toBe("channel.fail.private");
    expect(deliveryHint("the channel has no address or credential yet")).toBe("channel.fail.noSecret");
    expect(deliveryHint("telegram needs a chat id")).toBe("channel.fail.address");
  });

  it("falls back to a generic sentence for anything else", () => {
    expect(deliveryHint("something new")).toBe("channel.fail.other");
    expect(deliveryHint(undefined)).toBe("channel.fail.other");
  });
});
