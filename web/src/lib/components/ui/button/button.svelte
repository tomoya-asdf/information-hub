<script lang="ts">
  import { tv } from 'tailwind-variants';
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  const variants = tv({
    base: 'button',
    variants: { variant: { default: 'button-primary', outline: 'button-outline', ghost: 'button-ghost', danger: 'button-danger' }, size: { default: '', icon: 'button-icon', sm: 'button-sm' } },
    defaultVariants: { variant: 'default', size: 'default' },
  });
  let { variant = 'default', size = 'default', type = 'button', class: className, children, ...rest }: HTMLButtonAttributes & {
    variant?: 'default' | 'outline' | 'ghost' | 'danger'; size?: 'default' | 'icon' | 'sm'; children?: Snippet;
  } = $props();
</script>

<button {...rest} {type} class={[variants({ variant, size }), className]}>{@render children?.()}</button>
