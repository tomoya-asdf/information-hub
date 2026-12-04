import { z } from 'zod';

export const slugSchema = z.string().regex(/^[a-z0-9][a-z0-9_-]{0,63}$/, '識別子には英小文字、数字、ハイフン、アンダースコアを使用してください');
export const nameSchema = z.string().trim().min(1, '名前を入力してください').max(300);
export const credentialsSchema = z.object({ email: z.email('メールアドレスを確認してください'), password: z.string().min(1, 'パスワードを入力してください') });

export async function validateData(schema: Record<string, unknown>, data: Record<string, unknown>) {
  const [{ default: Ajv2020 }, { default: addFormats }] = await Promise.all([import('ajv/dist/2020.js'), import('ajv-formats')]);
  const validator = new Ajv2020({ allErrors: true, strict: false, validateFormats: true });
  addFormats(validator);
  const validate = validator.compile(schema);
  if (!validate(data)) throw new Error(validate.errors?.map((e) => `${e.instancePath || '/'} ${e.message}`).join('\n') || 'スキーマの検証に失敗しました');
}
