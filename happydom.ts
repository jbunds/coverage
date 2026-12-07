import { GlobalRegistrator } from "@happy-dom/global-registrator"
import { Browser           } from "happy-dom"

const browser = new Browser({
  settings: {
    enableIframePageLoading: true,
  }
})

GlobalRegistrator.register(browser)
window.happyDOM.setURL('file:///index.html')
