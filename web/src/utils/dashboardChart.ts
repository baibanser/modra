// 仪表盘图表按需装配：仅引入折线图、网格、Tooltip 与 Canvas 渲染器。
// 独立模块供 dashboard 路由动态导入，避免完整 ECharts 进入首屏或整库打包。
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

echarts.use([LineChart, GridComponent, TooltipComponent, CanvasRenderer])

export { echarts }
export type { EChartsType } from 'echarts/core'
