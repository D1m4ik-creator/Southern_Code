import { describe, expect, it } from "vitest";
import { SerialQueue } from "@/shared/lib/serial-queue";
describe("Task mutation queue", () => {
  it("serializes writes of one task and lets another task proceed", async () => {
    const queue = new SerialQueue();
    const order: string[] = [];
    let release!: () => void;
    const gate = new Promise<void>((r) => {
      release = r;
    });
    const one = queue.run("one", async () => {
      order.push("save:start");
      await gate;
      order.push("save:end");
    });
    const two = queue.run("one", async () => {
      order.push("check");
    });
    await queue.run("other", async () => {
      order.push("independent");
    });
    expect(order).toEqual(["save:start", "independent"]);
    release();
    await Promise.all([one, two]);
    expect(order).toEqual(["save:start", "independent", "save:end", "check"]);
  });
  it("does not leave a task locked after a failed request", async () => {
    const queue = new SerialQueue();
    await expect(
      queue.run("task", async () => {
        throw new Error("conflict");
      }),
    ).rejects.toThrow("conflict");
    await expect(queue.run("task", async () => 6)).resolves.toBe(6);
  });
});
