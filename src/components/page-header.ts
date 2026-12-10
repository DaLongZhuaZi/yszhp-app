export function pageHeader(title: string, detail?: string): HTMLElement {
  const header = document.createElement("header");
  header.className = "page-heading";
  const heading = document.createElement("h1");
  heading.textContent = title;
  header.append(heading);
  if (detail) {
    const description = document.createElement("p");
    description.textContent = detail;
    header.append(description);
  }
  return header;
}
