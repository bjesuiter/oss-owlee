import { returnPath, type Meta } from "./api";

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
