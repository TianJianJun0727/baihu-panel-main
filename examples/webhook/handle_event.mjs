import { readFile } from 'node:fs/promises';
async function main() {
  const bodyPath = process.env.BAIHU_WEBHOOK_BODY_FILE;
  const contextPath = process.env.BAIHU_WEBHOOK_CONTEXT_FILE;
  if (!bodyPath || !contextPath) throw new Error('This task requires a native Webhook context');
  const raw = await readFile(bodyPath, 'utf8');
  const context = JSON.parse(await readFile(contextPath, 'utf8'));
  // Keep large integer business identifiers as strings in JSON.
  const payload = raw.length ? JSON.parse(raw) : null;
  console.log(JSON.stringify({delivery_id: context.delivery_id, order_id: payload?.orderId ?? null}));
}
main().catch(error => { console.error(error.message); process.exitCode = 1; });
