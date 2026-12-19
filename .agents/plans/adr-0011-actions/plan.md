# تنفيذ ADR-0011: الأفعال المسموحة

> English: implementation plan for ADR-0011 (systemd only). Branch `feat/allowlisted-actions`, one draft PR,
> one commit per phase, security review on the code before merge.

المرجع: `Plan/ADR/0011-allowlisted-actions.md` و `Plan/ADR/0011-threat-model.md`.

## المراحل

- [x] **1. `internal/act`**: الـ parse الصارم للملف وفحص الملكية، وقواعد الأسماء (T2، T12، T16، T17، T19)، وبناء الـ argv والـ hash، وبروتوكول الـ socket. اختبارات جدولية.
- [x] **2. الـ executor** (`vpswatch act`، linux بس):
  - `SO_PEERCRED` و flock والعدّاد قبل التنفيذ.
  - فحص `LoadState`، والـ daemon بتاع pm2، وشجرة nginx.
  - التنفيذ بـ Credential و env ثابت و timeout، وسجل root-only، وعملية `log`.
  - ‏`deploy/systemd/vpswatch-act.socket` و `vpswatch-act@.service`، والـ installer.
- [x] **3. الـ agent**:
  - ‏`actions.list` و `action.prepare` و `action.run` على الـ IPC.
  - الـ nonce مربوط بالـ id والـ hash والـ session، وفعل واحد في المرة و 10 في الساعة.
  - الرفض لو `web.listen` متحدد من غير opt-in.
  - event ‏`action_run` وإشعار، ومقارنة سجل الـ executor بالـ store عند البداية.
- [x] **4. الـ web**: ‏`GET /api/actions` و `POST /api/actions/prepare|run` بـ guards الكتابة، و 403 لأي session ‏remote.
- [x] **5. الـ UI والمحادثة**:
  - صفحة الأفعال (الـ allowlist وآخر التنفيذات)، وزرار «نفّذ» بتأكيد يعرض الأمر بالظبط.
  - أداة `propose_action` وكارت `vpswatch-action`.
- [x] **6. Docs والمراجعة**: ARCHITECTURE والـ README والـ example. مراجعة أمنية وكود على الـ diff، و harness محلي.
