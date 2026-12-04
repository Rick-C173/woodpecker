/** 把登录结果转成 Playwright storageState（token/user 存 localStorage，见 web/src/lib/auth.ts）。 */

import { WEB_ORIGIN } from './env';
import type { AuthResult } from './api';

export function storageStateFor(auth: AuthResult) {
  const user = {
    user_id: auth.user_id,
    username: auth.username,
    is_admin: auth.is_admin,
    must_change_password: auth.must_change_password,
    display_name: auth.display_name,
  };
  return {
    cookies: [],
    origins: [
      {
        origin: WEB_ORIGIN,
        localStorage: [
          { name: 'wp-token', value: auth.token },
          { name: 'wp-user', value: JSON.stringify(user) },
        ],
      },
    ],
  };
}
