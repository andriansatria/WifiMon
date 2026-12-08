import '../css/app.css';
import htmx from 'htmx.org';
import { Chart, registerables } from 'chart.js';

Chart.register(...registerables);
Chart.defaults.font.family = 'Inter, ui-sans-serif, system-ui, sans-serif';
Chart.defaults.color = '#526072';
Chart.defaults.borderColor = '#E2E8F0';

declare global {
    interface Window {
        htmx: typeof htmx;
    }
}
window.htmx = htmx;

type Series = { label: string; data: number[]; color: string };
type ChartSpec = { labels: string[]; series: Series[]; unit?: string };

function formatRate(v: number): string {
    if (v >= 1e6) return (v / 1e6).toFixed(1) + ' Mbps';
    if (v >= 1e3) return (v / 1e3).toFixed(0) + ' kbps';
    return v.toFixed(0) + ' bps';
}

function mountCharts(root: ParentNode): void {
    root.querySelectorAll<HTMLCanvasElement>('canvas[data-chart]').forEach((canvas) => {
        if (canvas.dataset.mounted) return;
        canvas.dataset.mounted = '1';
        const spec = JSON.parse(canvas.dataset.chart ?? '{}') as ChartSpec;
        new Chart(canvas, {
            type: 'line',
            data: {
                labels: spec.labels,
                datasets: spec.series.map((s) => ({
                    label: s.label,
                    data: s.data,
                    borderColor: s.color,
                    backgroundColor: s.color + '22',
                    fill: true,
                    tension: 0.25,
                    pointRadius: 0,
                    borderWidth: 2,
                })),
            },
            options: {
                responsive: true,
                maintainAspectRatio: false,
                animation: false,
                interaction: { mode: 'index', intersect: false },
                plugins: {
                    legend: { position: 'bottom', labels: { boxWidth: 12, usePointStyle: true } },
                    tooltip: {
                        callbacks: {
                            label: (ctx) => `${ctx.dataset.label}: ${formatRate(Number(ctx.parsed.y))}`,
                        },
                    },
                },
                scales: {
                    x: { grid: { display: false }, ticks: { maxTicksLimit: 8 } },
                    y: { beginAtZero: true, ticks: { callback: (v) => formatRate(Number(v)) } },
                },
            },
        });
    });
}

document.addEventListener('DOMContentLoaded', () => mountCharts(document));
document.addEventListener('htmx:afterSwap', (e) => mountCharts(e.target as ParentNode));

document.addEventListener('click', (e) => {
    const toggle = (e.target as HTMLElement).closest('[data-nav-toggle]');
    if (toggle) document.getElementById('mobile-nav')?.classList.toggle('hidden');
});
