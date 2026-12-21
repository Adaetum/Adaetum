// The account service accepts passwords of 12 to 128 characters and nothing else
// (adaetum/auth/src/auth.ts, minPasswordLength and maxPasswordLength). These are the
// same numbers, so what the form shows is what the server will enforce.
export const PASSWORD_MIN = 12;
export const PASSWORD_MAX = 128;

export function passwordAcceptable(password: string): boolean {
  return password.length >= PASSWORD_MIN && password.length <= PASSWORD_MAX;
}
