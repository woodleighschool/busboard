import { defineConfig } from "oxlint";

export default defineConfig({
  ignorePatterns: [
    "dist/**",
    "src/lib/api-client/**",
    "src/routeTree.gen.ts",
    "src/components/ui/**",
  ],
  plugins: ["eslint", "typescript", "unicorn", "oxc", "react", "jsx-a11y"],
  categories: {
    correctness: "error",
    suspicious: "error",
  },
  rules: {
    "react/react-in-jsx-scope": "off",
  },
});
