import "server-only";

import * as client from "openid-client";

import { env } from "../env";

// 登入服務的設定（端點網址等），第一次使用時讀取，之後重複使用。
// 本機是 apps/api/cmd/devidp，正式環境是 Cognito；兩者都是標準的 OIDC，差別只在環境變數。
let cached: Promise<client.Configuration> | undefined;

function configuration(): Promise<client.Configuration> {
  cached ??= client
    .discovery(new URL(env.oidcIssuer), env.oidcClientId, env.oidcClientSecret, undefined, {
      // 本機的登入服務只有 http；正式環境的 issuer 是 https，不會走到這裡。
      timeout: 5, // 秒。登入服務沒有回應時快點失敗，之後的每個請求也適用。
      execute: env.oidcIssuer.startsWith("http://") ? [client.allowInsecureRequests] : [],
    })
    .catch((error) => {
      cached = undefined; // 失敗不能記住，否則登入服務恢復後還是一直失敗。
      throw error;
    });
  return cached;
}

const callbackUrl = () => new URL("/auth/callback", env.appUrl).href;

// 登入開始時產生、要留到回跳時核對的值。
export type LoginAttempt = {
  verifier: string;
  state: string;
  nonce: string;
  returnTo: string;
};

export async function startLogin(returnTo: string): Promise<{ url: URL; attempt: LoginAttempt }> {
  const attempt = {
    verifier: client.randomPKCECodeVerifier(),
    state: client.randomState(),
    nonce: client.randomNonce(),
    returnTo,
  };
  const url = client.buildAuthorizationUrl(await configuration(), {
    redirect_uri: callbackUrl(),
    scope: "openid email",
    code_challenge: await client.calculatePKCECodeChallenge(attempt.verifier),
    code_challenge_method: "S256",
    state: attempt.state,
    nonce: attempt.nonce,
  });
  return { url, attempt };
}

export type Tokens = {
  accessToken: string;
  refreshToken?: string;
  expiresIn: number;
  email?: string;
};

// 用回跳網址上的授權碼換 token。state、nonce、PKCE 任何一項不符都會丟出錯誤。
export async function finishLogin(search: string, attempt: LoginAttempt): Promise<Tokens> {
  // 自己組網址，不用請求的網址：在 Caddy 後面看到的主機名稱不一定和瀏覽器相同。
  const url = new URL(callbackUrl());
  url.search = search;
  const response = await client.authorizationCodeGrant(await configuration(), url, {
    pkceCodeVerifier: attempt.verifier,
    expectedState: attempt.state,
    expectedNonce: attempt.nonce,
  });
  return toTokens(response);
}

export async function refreshTokens(refreshToken: string): Promise<Tokens> {
  return toTokens(await client.refreshTokenGrant(await configuration(), refreshToken));
}

function toTokens(
  response: client.TokenEndpointResponse & client.TokenEndpointResponseHelpers,
): Tokens {
  const email = response.claims()?.email;
  return {
    accessToken: response.access_token,
    refreshToken: response.refresh_token,
    expiresIn: response.expiresIn() ?? 3600,
    email: typeof email === "string" ? email : undefined,
  };
}

// 登出要連登入服務那邊的狀態一起清掉，否則按下登入會直接又登入同一個人。
// client_id 與 logout_uri 是 Cognito 的參數，不是 OIDC 標準的 post_logout_redirect_uri。
export async function logoutUrl(): Promise<URL> {
  const endpoint = (await configuration()).serverMetadata().end_session_endpoint;
  if (!endpoint) {
    return new URL("/", env.appUrl);
  }
  const url = new URL(endpoint);
  url.searchParams.set("client_id", env.oidcClientId);
  url.searchParams.set("logout_uri", new URL("/", env.appUrl).href);
  return url;
}
