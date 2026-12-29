<script lang="ts">
  import { createMutation, createQuery } from "@tanstack/svelte-query";
  import { api, type Meta } from "@/lib/api";
  import { ownerSetupHint, startOwnerSetup } from "@/lib/oidc";
  import Button from "@/svelte/components/ui/Button.svelte";
  import ErrorText from "@/svelte/components/ui/ErrorText.svelte";
  import { useConsumedToken } from "./helpers.svelte";
  import AuthShell from "./AuthShell.svelte";
  import SetupForm from "./SetupForm.svelte";

  const token = useConsumedToken();
  const meta = createQuery(() => ({ queryKey: ["meta"], queryFn: () => api<Meta>("/api/meta") }));
  const provider = $derived(meta.data?.oidc_provider);
  let method = $state("local");
  const setup = createMutation(() => ({ mutationFn: startOwnerSetup }));
  const failed = new URLSearchParams(window.location.search).has("oidc_error");
</script>

{#if !token}
  <AuthShell title="Set up Owlee" subtitle="The first account becomes the owner of this install.">
    <p class="text-sm text-[var(--ui-fg-faint)]">
      {#if failed}<span role="alert">OIDC setup failed. Check your identity and reopen the setup link. </span>{/if}
      Open the setup link in the server logs. Restart the server to print a new one. The account you create there becomes the owner.
    </p>
    {#snippet footer()}Already set up? <a data-route class="auth-text-link" href="/login">Sign in</a>{/snippet}
  </AuthShell>
{:else}
  <AuthShell
    title="Create the owner account"
    subtitle="This account manages the install. Setup can only be completed once."
  >
    <fieldset class="mb-5 space-y-2 text-sm">
      <legend class="sr-only">Owner sign-in method</legend>
      <label class="flex items-center gap-2">
        <input type="radio" name="owner" value="local" bind:group={method} />
        Local account
      </label>
      <label class="flex items-center gap-2">
        <input type="radio" name="owner" value="oidc" bind:group={method} disabled={!provider} aria-describedby="oidc-hint" />
        OIDC identity
      </label>
      <p id="oidc-hint" class="text-xs text-[var(--ui-fg-faint)]">{ownerSetupHint(meta.data)}</p>
    </fieldset>
    {#if method === "oidc" && provider}
      <ErrorText error={setup.error} />
      <Button class="w-full" variant="primary" disabled={setup.isPending} onclick={() => setup.mutate(token)}>
        Continue with {provider}
      </Button>
    {:else}
      <SetupForm {token} />
    {/if}
    {#snippet footer()}Already set up? <a data-route class="auth-text-link" href="/login"> Sign in </a>{/snippet}
  </AuthShell>
{/if}
