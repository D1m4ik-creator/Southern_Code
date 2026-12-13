const guards = new Set<() => Promise<void>>();
export function registerNavigationGuard(guard: () => Promise<void>) {
  guards.add(guard);
  return () => {
    guards.delete(guard);
  };
}
export function hasNavigationGuards() {
  return guards.size > 0;
}
export async function runNavigationGuards() {
  await Promise.all([...guards].map((guard) => guard()));
}
