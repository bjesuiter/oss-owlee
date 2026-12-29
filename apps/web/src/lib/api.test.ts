import { afterEach, beforeAll, expect, test } from "bun:test";

// api.ts reads the page URL, localStorage and fetch; these stand in for the browser.
const assigned: string[] = [];
const location = { pathname: "/monitors/42", search: "?tab=checks", assign: (url: string) => assigned.push(url) };
Object.assign(globalThis, { window: { location }, localStorage: { getItem: () => null, setItem: () => {} } });

let api: typeof import("./api").api;
let returnPath: typeof import("./api").returnPath;
let ApiError: typeof import("./api").ApiError;
let queryClient: typeof import("./query-client").queryClient;
beforeAll(async () => {
  ({ api, ApiError, returnPath } = await import("./api"));
  ({ queryClient } = await import("./query-client"));
});

function respond(status: number, body: string | null, contentType = "application/json") {
  globalThis.fetch = (async () => new Response(body, { status, headers: { "content-type": contentType } })) as unknown as typeof fetch;
}

afterEach(() => {
  assigned.length = 0;
  queryClient.clear();
});

async function failure(path = "/api/monitors") {
  try {
    await api(path);
  } catch (error) {
    return error as InstanceType<typeof ApiError>;
  }
  throw new Error("expected the request to fail");
}

test("an HTML error page from a proxy reads as a server error with its status", async () => {
  respond(502, "<html><body>Bad Gateway</body></html>", "text/html");
  const error = await failure();
  expect(error).toBeInstanceOf(ApiError);
  expect(error.status).toBe(502);
  expect(error.message).toBe("Server error (502)");
});

test("a JSON problem keeps its detail and fields", async () => {
  respond(422, JSON.stringify({ detail: "Name is taken.", fields: { name: "taken" } }));
  const error = await failure();
  expect(error.message).toBe("Name is taken.");
  expect(error.fields).toEqual({ name: "taken" });
});

test("a 401 after sign-in sends the user to sign in again, then back to this page", async () => {
  queryClient.setQueryData(["me"], { id: "u1", workspaces: [] });
  respond(401, JSON.stringify({ detail: "unauthorized" }));
  expect((await failure()).status).toBe(401);
  expect(assigned).toEqual([`/login?from=${encodeURIComponent("/monitors/42?tab=checks")}`]);
});

test("a 401 before `me` loads, or from a sign-in endpoint, stays on the page", async () => {
  respond(401, JSON.stringify({ detail: "unauthorized" }));
  await failure();
  queryClient.setQueryData(["me"], { id: "u1", workspaces: [] });
  await failure("/api/auth/login");
  expect(assigned).toEqual([]);
});

test("sign-in returns only to a path on this origin", () => {
  for (const from of ["/", "/monitors/42?tab=checks", "/errors?q=a//b"]) expect(returnPath(from)).toBe(from);
  for (const from of [null, "", "monitors", "https://evil.test", "//evil.test", "/\\evil.test", "/\t/evil.test", "/\n\\evil.test"]) {
    expect(returnPath(from)).toBe("/");
  }
});

test("logout marks the login URL only when an OIDC provider is enabled", async () => {
  const { signOut } = await import("./api");
  respond(204, null);
  for (const [user, target] of [
    [{}, "/login"],
    [{ oidc_enabled: true }, "/login?signed_out=1"],
  ] as const) {
    queryClient.setQueryData(["me"], user);
    expect(await signOut()).toBe(target);
    expect(queryClient.getQueryData(["me"])).toBeUndefined();
  }
});

test("OIDC redirects only for a configured, initialized, signed-out dashboard visit", async () => {
  const { loginOptions } = await import("./oidc");
  const meta = {
    database: "sqlite", public_origin: "", version: "", demo: null,
    signup_open: false, setup_complete: true, oidc_provider: "Pocket ID", oidc_only: true,
  };
  const login = loginOptions(meta, "/login", "?from=%2Fmonitors");
  expect(login.redirect).toBe(true);
  expect(login.password).toBe(false);
  expect(login.start).toBe("/api/auth/oidc/start?from=%2Fmonitors");
  for (const search of ["?signed_out=1", "?oidc_error=1"]) {
    const stopped = loginOptions(meta, "/login", search);
    expect(stopped.redirect).toBe(false);
    expect(stopped.provider).toBe("Pocket ID");
  }
  expect(loginOptions(meta, "/login/local", "").password).toBe(true);
  expect(loginOptions(meta, "/login/local", "").redirect).toBe(false);
  expect(loginOptions({ ...meta, setup_complete: false }, "/login", "").redirect).toBe(false);
  expect(loginOptions({ ...meta, oidc_only: false }, "/login", "").password).toBe(true);
});
