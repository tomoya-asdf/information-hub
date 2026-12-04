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

  onMount(() => {
    const instance = init(container);
    chart = instance;
    const resize = new ResizeObserver(() => instance.resize()); resize.observe(container);
    return () => { resize.disconnect(); instance.dispose(); };
  });

  $effect(() => {
    const label = String(options.label ?? 'label');
    const value = String(options.value ?? 'count');
    const line = options.kind === 'line';
    chart?.setOption({
      textStyle: { fontFamily: 'inherit', color: '#52645f' },
      tooltip: { trigger: 'axis', renderMode: 'richText', confine: true },
      grid: { top: 12, right: 16, bottom: 42, left: 54 },
      xAxis: { type: 'category', data: rows.map((r) => String(r[label] ?? '—')), axisLabel: { color: '#52645f', overflow: 'truncate', width: 100 }, axisLine: { lineStyle: { color: '#dce6e1' } } },
      yAxis: { type: 'value', axisLabel: { color: '#52645f' }, splitLine: { lineStyle: { color: '#e8efeb' } } },
      series: [{ type: line ? 'line' : 'bar', data: rows.map((r) => r[value] != null && Number.isFinite(Number(r[value])) ? Number(r[value]) : null), color: '#277459', smooth: line, barMaxWidth: 42 }],
    });
  });
</script>

<div class="chart-canvas" bind:this={container} role="img" aria-label="集計グラフ"></div>
