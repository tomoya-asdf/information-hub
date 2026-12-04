<script lang="ts">
  import { onMount } from 'svelte';
  import maplibre, { type Map as MapInstance, type Marker } from 'maplibre-gl';
  import 'maplibre-gl/dist/maplibre-gl.css';
  let { rows, options }: { rows: Record<string, unknown>[]; options: Record<string, unknown> } = $props();
  let container: HTMLDivElement;
  let map = $state.raw<MapInstance>();
  let problem = $state('');

  onMount(() => {
    let instance: MapInstance;
    try {
      instance = new maplibre.Map({ container, center: [0, 25], zoom: 1, maxZoom: 19, style: {
        version: 8, sources: { osm: { type: 'raster', tileSize: 256, maxzoom: 19, tiles: ['https://tile.openstreetmap.org/{z}/{x}/{y}.png'], attribution: '© <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>' } },
        layers: [{ id: 'osm', type: 'raster', source: 'osm' }],
      } });
      instance.addControl(new maplibre.NavigationControl({ showCompass: false }));
      map = instance;
    } catch { problem = '地図を表示するには WebGL が必要です。'; return; }
    const resize = new ResizeObserver(() => instance.resize()); resize.observe(container);
    return () => { resize.disconnect(); instance.remove(); };
  });
  $effect(() => {
    const instance = map;
    if (!instance) return;
    const latitude = String(options.latitude ?? 'lat'); const longitude = String(options.longitude ?? 'lon');
    const label = String(options.label ?? 'title');
    const markers: Marker[] = []; const bounds = new maplibre.LngLatBounds();
    for (const row of rows) {
      const lat = row[latitude]; const lon = row[longitude];
      if (typeof lat !== 'number' || typeof lon !== 'number' || !Number.isFinite(lat) || !Number.isFinite(lon) || Math.abs(lat) > 90 || Math.abs(lon) > 180) continue;
      const marker = new maplibre.Marker({ color: '#277459' }).setLngLat([lon, lat]).setPopup(new maplibre.Popup().setText(String(row[label] ?? `${lat}, ${lon}`))).addTo(instance);
      markers.push(marker); bounds.extend([lon, lat]);
    }
    if (markers.length) instance.fitBounds(bounds, { padding: 35, maxZoom: 13, duration: 0 });
    return () => { for (const marker of markers) marker.remove(); };
  });
</script>

{#if problem}<p class="error-box">{problem}</p>{/if}<div class="map-canvas" bind:this={container} aria-label="位置情報の地図"></div>
