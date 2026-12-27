import { createApp } from "vue";
import { createPinia } from "pinia";
import App from "./app/App.vue";
import { i18n } from "./app/i18n";
import { router } from "./app/router";
import { useTheme } from "./shared/ui/theme";
import "./styles/index.css";

useTheme().initTheme();

const app = createApp(App);
app.use(createPinia());
app.use(i18n);
app.use(router);
app.mount("#app");
