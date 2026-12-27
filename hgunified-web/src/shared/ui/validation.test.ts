import { describe, expect, it } from "vitest";
import { validateEmail, validateName, validatePassword, validatePostInput } from "./validation";

describe("form validation helpers", () => {
  it("validates email, name, password, and post fields", () => {
    expect(validateEmail("bad-email")).toBeDefined();
    expect(validateEmail("demo@example.com")).toBeUndefined();
    expect(validateName("A")).toBeDefined();
    expect(validateName("Hung")).toBeUndefined();
    expect(validatePassword("short", 8)).toBeDefined();
    expect(validatePassword("StrongPass1!", 8)).toBeUndefined();
    expect(validatePostInput("No", "")).toEqual({
      title: "Title must be between 3 and 200 characters.",
      content: "Content is required.",
    });
    expect(validatePostInput("Valid title", "Valid body")).toEqual({});
  });
});
