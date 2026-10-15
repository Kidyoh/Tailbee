// Tree-shaken ECharts build, loaded on demand so it stays off the critical path.
import { BarChart, LineChart } from "echarts/charts";
import { AriaComponent, BrushComponent, GridComponent, TooltipComponent } from "echarts/components";
import * as echarts from "echarts/core";
import { CanvasRenderer } from "echarts/renderers";

echarts.use([LineChart, BarChart, GridComponent, TooltipComponent, BrushComponent, AriaComponent, CanvasRenderer]);

export { echarts };
