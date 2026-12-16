import { GlobalRegistrator } from "@happy-dom/global-registrator"
import { Browser           } from "happy-dom"

declare global {
  interface Window { happyDOM: { setURL(url: string): void } }
}

const browser = new Browser({
  settings: {
    enableIframePageLoading: true,
  }
})

GlobalRegistrator.register(browser)
window.happyDOM.setURL('file:///index.html')
