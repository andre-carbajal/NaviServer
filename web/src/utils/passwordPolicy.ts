export type PasswordRuleId =
  | 'minLength'
  | 'uppercase'
  | 'lowercase'
  | 'number'
  | 'special';

export interface PasswordRuleEvaluation {
  id: PasswordRuleId;
  met: boolean;
}

export const MIN_SETUP_PASSWORD_LENGTH = 8;

export function evaluatePasswordPolicy(
  password: string,
): PasswordRuleEvaluation[] {
  return [
    {
      id: 'minLength',
      met: Array.from(password).length >= MIN_SETUP_PASSWORD_LENGTH,
    },
    { id: 'uppercase', met: /\p{Lu}/u.test(password) },
    { id: 'lowercase', met: /\p{Ll}/u.test(password) },
    { id: 'number', met: /\d/.test(password) },
    { id: 'special', met: /[^\p{L}\p{N}\s]/u.test(password) },
  ];
}

export function isPasswordPolicyMet(password: string): boolean {
  return evaluatePasswordPolicy(password).every((rule) => rule.met);
}
