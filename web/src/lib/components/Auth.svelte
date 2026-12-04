<script lang="ts">
  import { ArrowRight, Layers3, KeyRound, LockKeyhole } from '$lib/icons';
  import { api, errorMessage, type User } from '$lib/api';
  import { credentialsSchema } from '$lib/validation';
  import Button from './ui/button/button.svelte';

  let { setup, enter }: { setup: boolean; enter: (u: User) => void } = $props();
  let email = $state('');
  let password = $state('');
  let token = $state('');
  let busy = $state(false);
  let problem = $state('');

  async function submit(event: SubmitEvent) {
    event.preventDefault(); problem = ''; busy = true;
    try {
      const result = credentialsSchema.safeParse({ email, password });
      if (!result.success) throw new Error(result.error.issues[0].message);
      const user = await api<User>(setup ? '/setup' : '/login', 'POST', setup ? { ...result.data, token: token.trim() } : result.data);
      enter(user);
    } catch (e) { problem = errorMessage(e); } finally { busy = false; }
  }
</script>

<div class="auth-layout">
  <section class="auth-brand">
    <div class="brand"><span class="brand-icon"><Layers3 size={21} /></span><span>information<span class="brand-dot">.</span>hub</span></div>
    <div class="auth-brand-text"><h1>データを集め、<br />一か所で見渡す。</h1><p>コレクション、ダッシュボード、外部連携をひとつのワークスペースで管理できます。</p></div>
    <div class="auth-pattern" aria-hidden="true"><span></span><span></span><span></span></div>
  </section>
  <main class="auth-main">
    <section class="auth-form">
      <div class="feature-icon">{#if setup}<KeyRound size={22} />{:else}<LockKeyhole size={22} />{/if}</div>
      <h2>{setup ? '初回セットアップ' : 'ログイン'}</h2>
      <p>{setup ? '管理者アカウントを作成します。' : 'ワークスペースにログインします。'}</p>
      <form class="form-stack" onsubmit={submit}>
        {#if setup}<label>初回設定トークン<input type="password" bind:value={token} autocomplete="off" required placeholder="セットアップ時に発行されたトークン" /></label>{/if}
        <label>メールアドレス<input type="email" bind:value={email} autocomplete="username" placeholder="you@example.com" required /></label>
        <label>パスワード<input type="password" bind:value={password} autocomplete={setup ? 'new-password' : 'current-password'} minlength={setup ? 12 : undefined} required />{#if setup}<small>12〜72 バイトで設定</small>{/if}</label>
        {#if problem}<p class="error-box" role="alert">{problem}</p>{/if}
        <Button type="submit" disabled={busy}>{setup ? '管理者を作成' : 'ログイン'}<ArrowRight size={16} /></Button>
      </form>
    </section>
  </main>
</div>
