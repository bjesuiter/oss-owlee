import { api, returnPath, type Meta } from "./api";

export function loginOptions(meta: Meta | undefined, pathname: string, search: string) {
  const params = new URLSearchParams(search);
  const local = pathname === "/login/local";
  const provider = meta?.setup_complete && !local ? meta.oidc_provider : undefined;
  const failed = params.has("oidc_error");
  const signedOut = params.has("signed_out");
  const start = "/api/auth/oidc/start?from=" + encodeURIComponent(returnPath(params.get("from")));
  return {
    provider, failed, signedOut, start,
    password: !!meta && (local || !meta.oidc_only),
    redirect: !!(provider && meta?.oidc_only && !failed && !signedOut),
  };
}

export async function startOwnerSetup(token: string) {
  const { url } = await api<{ url: string }>("/api/setup/oidc", {
    method: "POST",
    body: JSON.stringify({ token }),
  });
  window.location.assign(url);
}

export function ownerSetupHint(meta: Meta | undefined) {
  if (!meta) return "Checking the server configuration…";
  return meta.oidc_provider
    ? `The identity you use at ${meta.oidc_provider} will become the owner. A verified email is required.`
    : "No OIDC provider is configured. Set OWLEE_AUTH_MODE and the OIDC settings on the server, then restart Owlee.";
}
