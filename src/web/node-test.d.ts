declare module "node:test" {
  export function test(name: string, fn: () => Promise<void> | void): void;
  export default test;
}

declare module "node:assert/strict" {
  const assert: {
    equal(actual: unknown, expected: unknown, message?: string): void;
    rejects(fn: () => Promise<unknown>, error?: RegExp | Error): Promise<void>;
  };
  export default assert;
}
