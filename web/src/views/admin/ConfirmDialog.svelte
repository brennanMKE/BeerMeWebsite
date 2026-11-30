<!--
  The one confirm dialog (dialog.svelte.ts's ask()). A native modal <dialog>:
  the browser keeps focus inside it, closes it on Escape and puts focus back
  on the button that opened it. Focus starts on the safe choice when the
  action is destructive.
-->
<script lang="ts">
  import { answer, dialog } from './dialog.svelte';

  let el = $state<HTMLDialogElement | null>(null);
  let confirmButton = $state<HTMLButtonElement | null>(null);
  let cancelButton = $state<HTMLButtonElement | null>(null);
  const question = $derived(dialog.current);

  $effect(() => {
    if (!el) return;
    const open = el.hasAttribute('open');
    if (question && !open) {
      // jsdom has no showModal; the attribute is enough for the tests.
      if (el.showModal) el.showModal();
      else el.setAttribute('open', '');
      (question.danger ? cancelButton : confirmButton)?.focus();
    } else if (!question && open) {
      if (el.close) el.close();
      else el.removeAttribute('open');
    }
  });
</script>

<!-- A click on the backdrop lands on the dialog itself; Escape is the keyboard's way out. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog
  bind:this={el}
  aria-labelledby="confirm-title"
  aria-describedby="confirm-body"
  oncancel={(e) => {
    e.preventDefault();
    answer(false);
  }}
  onclick={(e) => {
    if (e.target === el) answer(false);
  }}
>
  <div class="box">
    <h2 id="confirm-title">{question?.title ?? ''}</h2>
    <p id="confirm-body">{question?.body ?? ''}</p>
    <div class="row">
      <button type="button" class="button" bind:this={cancelButton} onclick={() => answer(false)}>
        {question?.cancel ?? 'Not now'}
      </button>
      <button
        type="button"
        class="button {question?.danger ? 'danger solid' : 'primary'}"
        bind:this={confirmButton}
        onclick={() => answer(true)}
      >
        {question?.confirm ?? 'OK'}
      </button>
    </div>
  </div>
</dialog>

<style>
  dialog {
    width: calc(100% - 32px);
    max-width: 440px;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 14px;
    box-shadow: var(--shadow);
    background: var(--surface);
    color: var(--text);
    text-align: left;
  }
  dialog::backdrop {
    background: var(--backdrop);
  }
  .box {
    padding: 20px 22px;
  }
  h2 {
    margin: 0 0 8px;
    font-size: 20px;
  }
  p {
    margin: 0;
    line-height: 1.45;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 18px;
  }
</style>
