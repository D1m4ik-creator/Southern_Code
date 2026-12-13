import { describe, expect, it } from "vitest";
import {
  hasNavigationGuards,
  registerNavigationGuard,
  runNavigationGuards,
} from "@/shared/lib/navigation-guards";
describe("Unsaved work navigation guards", () => {
  it("waits for pending saves before allowing a transition", async () => {
    let saved = false;
    const remove = registerNavigationGuard(async () => {
      await Promise.resolve();
      saved = true;
    });
    expect(hasNavigationGuards()).toBe(true);
    await runNavigationGuards();
    expect(saved).toBe(true);
    remove();
    expect(hasNavigationGuards()).toBe(false);
  });
  it("cancels a transition if persistence fails", async () => {
    const remove = registerNavigationGuard(async () => {
      throw new Error("offline");
    });
    await expect(runNavigationGuards()).rejects.toThrow("offline");
    remove();
    await expect(runNavigationGuards()).resolves.toBeUndefined();
  });
});
