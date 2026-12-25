export function validateEmail(email: string): string | undefined {
  const trimmed = email.trim();
  if (!trimmed) return "Email is required.";
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(trimmed)) return "Enter a valid email address.";
  return undefined;
}

export function validatePassword(password: string, minLength = 8): string | undefined {
  if (!password) return "Password is required.";
  if (password.length < minLength) return `Password must be at least ${minLength} characters.`;
  return undefined;
}

export function validateName(name: string): string | undefined {
  const trimmed = name.trim();
  if (trimmed.length < 2 || trimmed.length > 100) {
    return "Name must be between 2 and 100 characters.";
  }
  return undefined;
}

export function validatePostInput(title: string, content: string): Record<string, string> {
  const errors: Record<string, string> = {};
  const t = title.trim();
  const c = content.trim();
  if (t.length < 3 || t.length > 200) {
    errors.title = "Title must be between 3 and 200 characters.";
  }
  if (c.length < 1 || c.length > 20000) {
    errors.content = "Content is required.";
  }
  return errors;
}
