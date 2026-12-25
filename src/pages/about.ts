import { pageHeader } from "../components/page-header";
import { navigate } from "../router";

const documents = {
  terms: {
    title: "使用协议",
    sections: [
      ["使用资料库", "你可以浏览、搜索、预览和下载可用资料。上传、云端收藏和部分互动需要登录。预览由原件生成，遇到版式差异可下载原文件。"],
      ["上传和分享", "只上传你有权提供给他人的资料。请勿上传或分享侵权内容、恶意文件、未经授权的个人信息或账号凭证。审核通过的资料可能公开供浏览和下载。"],
      ["审核和举报", "资料可能因审核、举报、权利人请求或安全原因被限制访问。发现问题可在文件所在目录使用「举报」，并注明文件名或路径和相关说明。"],
      ["账号安全", "请保管好账号、密码和邮件验证码。发现异常时，可以使用密码重置，并重新登录。"],
    ],
  },
  privacy: {
    title: "隐私说明",
    sections: [
      ["游客使用", "浏览和下载公开资料可以不登录。Web 在当前浏览器保存索引、搜索历史、阅读进度和离线文件；App 也可能把这些信息保存在设备上。可从相关历史或存储管理入口清理本地数据。"],
      ["账号与安全", "注册和登录使用邮箱和密码。服务端保存密码哈希，处理会话凭证、邮箱验证及找回密码。Cloudflare Turnstile 用于人机验证，腾讯云 SES 用于发送验证码。服务端使用请求 IP 做安全检查和限流。"],
      ["上传和互动", "上传时处理文件、文件名、校验值和审核状态。审核和预览可能处理文档内容。收藏和举报等同步功能会关联账号。请勿提交与资料无关的个人信息。"],
      ["本地和服务端数据", "退出登录会结束当前会话。清理浏览器或 App 数据影响本设备的缓存和阅读记录。资料或隐私问题可通过项目已有联系渠道反馈。"],
    ],
  },
  rights: {
    title: "资料与版权",
    sections: [
      ["资料与项目许可", "资料来自镜像及用户上传，文件、图片和文档的权利由其权利人持有。能访问或下载的资料，其转载与再分发仍按权利人提供的许可处理。项目代码的许可见「开源声明」。"],
      ["版权和隐私反馈", "可在文件处使用「举报」，说明文件路径、权利或隐私问题及便于核实的线索。请勿在举报中粘贴密码、身份证件或无关个人信息。"],
    ],
  },
  licenses: {
    title: "开源声明",
    sections: [
      ["云上资料库项目许可", "云上资料库的项目代码以 MITNC-1.1（MIT + No Capture）许可发布：除许可定义的排除方外，任何人可免费使用、复制、修改、合并、发布、分发、再许可和出售本项目代码，须保留版权声明与许可全文。站内资料的权利归各自权利人持有，不受本许可覆盖。许可全文见下方链接。"],
      ["第三方组件", "以下许可适用于对应第三方组件。项目标识和站内资料的授权以各自声明为准。"],
    ],
  },
} as const;

const notices = [
  ["云上资料库 MITNC-1.1 许可全文", "mitnc.txt"],
  ["MyGo 与运行时", "mygo.txt"],
  ["PDF.js", "pdfjs.txt"],
  ["go-pinyin", "go-pinyin.txt"],
  ["PureGo", "purego.txt"],
  ["Go 标准库", "go.txt"],
  ["golang.org/x/net 与 x/text", "go-x.txt"],
  ["Go 扩展包专利声明", "go-x-patents.txt"],
  ["Vite", "vite.txt"],
] as const;

export function renderAboutPage(container: HTMLElement, requested: string): () => void {
  const active = Object.hasOwn(documents, requested) ? requested as keyof typeof documents : "terms";
  const page = document.createElement("section");
  page.className = "search-page";
  const header = pageHeader("关于云上资料库");
  page.append(header);
  const nav = document.createElement("nav");
  nav.className = "option-group";
  nav.setAttribute("aria-label", "项目说明");
  for (const key of Object.keys(documents) as Array<keyof typeof documents>) {
    const link = document.createElement("button");
    link.type = "button";
    link.className = "option-btn" + (active === key ? " active" : "");
    if (active === key) link.setAttribute("aria-current", "page");
    link.textContent = documents[key].title;
    link.onclick = () => navigate("#/about?doc=" + key);
    nav.append(link);
  }
  const article = document.createElement("article");
  article.className = "surface project-document";
  const heading = document.createElement("h2");
  heading.textContent = documents[active].title;
  article.append(heading);
  for (const [title, detail] of documents[active].sections) {
    const subhead = document.createElement("h3");
    subhead.textContent = title;
    const p = document.createElement("p");
    p.textContent = detail;
    article.append(subhead, p);
  }
  if (active === "licenses") {
    const list = document.createElement("ul");
    for (const [label, file] of notices) {
      const li = document.createElement("li");
      const link = document.createElement("a");
      link.href = "/legal/licenses/" + file;
      link.target = "_blank";
      link.rel = "noopener";
      link.textContent = label;
      li.append(link);
      list.append(li);
    }
    article.append(list);
  }
  page.append(nav, article);
  container.replaceChildren(page);
  return () => {};
}
