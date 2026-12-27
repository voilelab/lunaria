import DOMPurify from 'dompurify'
import { marked } from 'marked'

const allowed = {
  ALLOWED_TAGS: ['p', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'ul', 'ol', 'li', 'strong', 'em', 'code', 'pre', 'blockquote', 'br', 'hr', 'del', 'a', 'table', 'thead', 'tbody', 'tr', 'td', 'th'],
  ALLOWED_ATTR: ['href'],
}

/** 轉成安全的 HTML。Vault 內的相對連結只保留文字，避免畫面被導走。 */
export function renderMarkdown(text: string): string {
  const fragment = DOMPurify.sanitize(marked.parse(text, { async: false }), { ...allowed, RETURN_DOM_FRAGMENT: true })
  if (!fragment) return ''
  for (const link of fragment.querySelectorAll('a')) {
    if (!/^https?:\/\//i.test(link.getAttribute('href') ?? '')) link.replaceWith(...link.childNodes)
  }
  const box = document.createElement('div')
  box.append(fragment)
  return box.innerHTML
}
