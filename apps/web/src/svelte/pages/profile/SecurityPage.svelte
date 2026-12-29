<script lang="ts">
  import SettingsView from "@/svelte/components/settings-view/SettingsView.svelte";
  import PasswordCard from "./PasswordCard.svelte";
  import { useMe } from "@/svelte/lib/workspace.svelte";
  const me = useMe();
</script>

<SettingsView title="Security">{#if me.data?.external_password}<p>Your identity provider manages sign-in.</p>{:else}<PasswordCard />{/if}</SettingsView>
