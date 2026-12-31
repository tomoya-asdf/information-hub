<script lang="ts">
  import { onMount } from 'svelte';
  import { init, use, type EChartsType } from 'echarts/core';
  import { BarChart, LineChart } from 'echarts/charts';
  import { GridComponent, TooltipComponent } from 'echarts/components';
  import { CanvasRenderer } from 'echarts/renderers';

  use([BarChart, LineChart, GridComponent, TooltipComponent, CanvasRenderer]);
  let { rows, options }: { rows: Record<string, unknown>[]; options: Record<string, unknown> } = $props();
  let container: HTMLDivElement;
  let chart = $state.raw<EChartsType>();
  let colors = $state({ label: '', line: '', grid: '', series: '', surface: '', ink: '' });

  onMount(() => {
    const instance = init(container);
    chart = instance;
    function updateColors() {
      const style = getComputedStyle(container);
      colors = {
        label: style.getPropertyValue('--muted').trim(),
        line: style.getPropertyValue('--line-control').trim(),
        grid: style.getPropertyValue('--line-subtle').trim(),
        series: style.getPropertyValue('--chart-series').trim(),
        surface: style.getPropertyValue('--surface').trim(),
        ink: style.getPropertyValue('--ink').trim(),
      };
    }
    updateColors();
    const theme = new MutationObserver(updateColors);
    theme.observe(document.documentElement, { attributeFilter: ['data-theme'] });
    const resize = new ResizeObserver(() => instance.resize()); resize.observe(container);
    return () => { theme.disconnect(); resize.disconnect(); instance.dispose(); };
  });

  $effect(() => {
    const label = String(options.label ?? 'label');
    const value = String(options.value ?? 'count');
    const line = options.kind === 'line';
    const points = options.reverse === true ? [...rows].reverse() : rows;
    chart?.setOption({
      textStyle: { fontFamily: 'inherit', color: colors.label },
      tooltip: { trigger: 'axis', renderMode: 'richText', confine: true, backgroundColor: colors.surface, borderColor: colors.line, textStyle: { color: colors.ink } },
      grid: { top: 12, right: 16, bottom: 42, left: 54 },
      xAxis: { type: 'category', data: points.map((r) => String(r[label] ?? '—')), axisLabel: { color: colors.label, overflow: 'truncate', width: 100 }, axisLine: { lineStyle: { color: colors.line } } },
      yAxis: { type: 'value', scale: options.scale === true, axisLabel: { color: colors.label }, splitLine: { lineStyle: { color: colors.grid } } },
      series: [{ type: line ? 'line' : 'bar', data: points.map((r) => r[value] != null && Number.isFinite(Number(r[value])) ? Number(r[value]) : null), color: colors.series, smooth: line && options.smooth !== false, barMaxWidth: 42 }],
    });
  });
</script>

<div class="chart-canvas" bind:this={container} role="img" aria-label="集計グラフ"></div>
