import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

// The component tests of the window, run with `npm test`. A test never reaches Go: it
// mocks the generated bindings and the Wails runtime, the two ways the window talks to
// the Go side. The Wails plugin of vite.config.ts is left out on purpose: it adds typed
// events to production builds, and it stops when the bindings have not been generated.
export default defineConfig({
  plugins: [react()],
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}"],
  },
});
