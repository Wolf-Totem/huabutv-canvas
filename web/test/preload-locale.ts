// 测试断言按简体中文源文案编写；happy-dom 的 navigator 默认是英文，首次访问会按浏览器语言选成 en-US。
// 这里在任何测试模块加载前把界面语言固定为 zh-CN，并预载按需中文业务区词典，
// 让脱离路由直接渲染画布/短剧/Agent 组件的单元测试也能同步拿到完整中文文案；
// 生产运行时仍由 FeatureModuleRegistry 按模块懒加载，不进入初始启动包。
import { useLocaleStore } from "@/stores/use-locale-store";
import { ensureI18nAreasLoaded } from "@/i18n";

useLocaleStore.setState({ locale: "zh-CN" });
await ensureI18nAreasLoaded(["canvasPage", "canvasA", "canvasB", "canvasC", "drama", "ecommerce"]);
