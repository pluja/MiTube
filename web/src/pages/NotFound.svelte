<script>
  import EmptyState from '../ui/EmptyState.svelte';
  import Button from '../ui/Button.svelte';
</script>

<EmptyState icon="search" title="This page isn't available">
  <p style="margin-bottom: 16px">Maybe the video was moved or renamed.</p>
  <Button href="/" variant="filled">Go home</Button>
</EmptyState>
