<script lang="ts">
  import { createQuery } from "@tanstack/svelte-query";
  import { route } from "@/svelte/lib/router.svelte";
  import { loginOptions } from "@/lib/oidc";
  import ErrorText from "@/svelte/components/ui/ErrorText.svelte";
  import { api } from "@/lib/api";
  import type { Meta } from "@/lib/api";
  import AuthShell from "./AuthShell.svelte";
  import LoginForm from "./LoginForm.svelte";

  const meta = createQuery(() => ({ queryKey: ["meta"], queryFn: () => api<Meta>("/api/meta") }));
  const login = $derived(loginOptions(meta.data, route.pathname, route.search));
  $effect(() => {
    if (login.redirect) window.location.replace(login.start);
  });
  const footer = $derived(meta.data?.signup_open ? signupLink : meta.data && !meta.data.setup_complete ? setupHint : null);
</script>

{#snippet signupLink()}Need an account? <a data-route class="auth-text-link" href="/register">Create one</a>{/snippet}
{#snippet setupHint()}Open the setup URL in the server logs. Restart the server to print a new one.{/snippet}
<AuthShell title="Sign in" subtitle="Status pages and uptime for the coolLabs stack." {footer}>
  <ErrorText error={meta.error} />
  {#if login.failed}<p role="alert">Sign-in failed. Try again or contact your administrator.</p>{/if}
  {#if login.signedOut && login.provider}<p>You signed out of Owlee.</p>{/if}
  {#if login.provider}<a class="auth-text-link" href={login.start}>Sign in with {login.provider}</a>{/if}
  {#if login.password}<LoginForm />{/if}
</AuthShell>
