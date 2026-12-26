// Runs inside the employer's page. Every call evaluates this whole file, then
// one of the functions it returns. Elements are tagged with data-njia, so an
// answer finds the field it was written for.
(() => {
  const clean = (s) => (s || '').replace(/\s+/g, ' ').trim()
  const short = (s, n = 300) => (s.length > n ? s.slice(0, n) : s)
  const textOf = (el) => clean(el && (el.innerText || el.textContent))

  // Only what's on screen: a script's text could pass for a thank-you.
  const seenText = () => clean(document.body && document.body.innerText)

  const shown = (el) => {
    if (!el || !el.isConnected) return false
    const box = el.getBoundingClientRect()
    const style = getComputedStyle(el)
    if (style.visibility === 'hidden' || style.display === 'none') return false
    // Traps for bots are parked off the page or squashed to nothing.
    return box.width > 2 && box.height > 2 && box.right + scrollX > 0 && box.bottom + scrollY > 0
  }
  const seeThrough = (el) => {
    for (let e = el; e && e !== document.body; e = e.parentElement) if (getComputedStyle(e).opacity === '0') return true
    return false
  }

  // When the user last touched this page. Njia's own events aren't trusted ones.
  if (!globalThis.njiaTouch) {
    const touch = (globalThis.njiaTouch = { at: 0 })
    for (const type of ['pointerdown', 'keydown']) addEventListener(type, (e) => e.isTrusted && (touch.at = Date.now()), true)
  }

  let next = 0
  const tag = (el) => {
    if (!el.dataset.njia) {
      while (document.querySelector(`[data-njia="n${next}"]`)) next++
      el.dataset.njia = `n${next}`
    }
    return el.dataset.njia
  }
  const find = (id) => document.querySelector(`[data-njia="${id}"]`)

  const named = (ids) => clean((ids || '').split(/\s+/).map((id) => id && textOf(document.getElementById(id))).filter(Boolean).join(' '))
  const ownLabel = (el) => {
    if (el.labels && el.labels.length) return clean([...el.labels].map(textOf).join(' '))
    return named(el.getAttribute('aria-labelledby')) || clean(el.getAttribute('aria-label'))
  }
  // The words just above a control that has no label of its own.
  const UPLOAD = /^(attach|upload|browse|choose|select|drop|drag|add)(( and drop| a| an| your| the| from)?( local| computer)? ?(files?|documents?|here|device)?)*( here)?( or .*)?$/i
  const nearby = (el) => {
    for (let e = el, up = 0; e && up < 4; e = e.parentElement, up++) {
      for (let s = e.previousElementSibling; s; s = s.previousElementSibling) {
        if (s.matches('input, select, textarea') || s.querySelector('input, select, textarea')) return ''
        const t = textOf(s)
        if (t && !(el.type === 'file' && UPLOAD.test(t))) return short(t)
      }
    }
    return ''
  }
  const labelOf = (el) => ownLabel(el) || nearby(el) || clean(el.placeholder) || clean((el.name || '').replace(/[_\-[\]]+/g, ' '))
  const groupLabel = (els) => {
    const box = els[0].closest('fieldset, [role=radiogroup], [role=group]')
    if (box) {
      const legend = box.querySelector('legend')
      const t = (legend && textOf(legend)) || named(box.getAttribute('aria-labelledby')) || clean(box.getAttribute('aria-label'))
      if (t) return t
    }
    // The smallest box around every option: its heading is the question.
    let around = els[0].parentElement
    while (around && !els.every((e) => around.contains(e))) around = around.parentElement
    const first = els[0].closest('label') || els[0]
    return (around && nearby(first)) || clean((els[0].name || '').replace(/[_\-[\]]+/g, ' '))
  }
  const hintOf = (el) => short(named(el.getAttribute('aria-describedby')), 200)
  const mustFill = (el, label) => el.required || el.getAttribute('aria-required') === 'true' || /\*\s*$|\*|\(required\)/i.test(label)
  // Some sites draw the star with CSS, so the words don't have it.
  const starred = (el) => !!el && (/(^|[\s_-])required([\s_-]|$)/i.test(el.getAttribute('class') || '') || ['::before', '::after'].some((p) => /[*✱]/.test(getComputedStyle(el, p).content)))
  const headingOf = (els) => {
    let around = els[0].parentElement
    while (around && !els.every((e) => around.contains(e))) around = around.parentElement
    for (let e = around, up = 0; e && up < 3; e = e.parentElement, up++) {
      const own = [...e.querySelectorAll('legend, label, h3, h4')].filter((l) => !els.some((o) => l.contains(o) || [...(o.labels || [])].includes(l)))
      if (own.length) return own.length === 1 ? own[0] : null
    }
    return null
  }
  const tidy = (label) => short(clean(label.replace(/\(required\)/gi, '').replace(/[*✱]/g, '').replace(/\(\s*\)/g, '').replace(/\s*:\s*$/, '')))

  const CONTROLS = 'input, select, textarea, [role=radio], [role=checkbox], button[aria-pressed]'
  const skipped = new Set(['hidden', 'submit', 'button', 'image', 'reset', 'search'])
  // Ashby asks Yes or No with two buttons that stay pressed, over an input
  // nobody sees. A toolbar's buttons look alike, but no question hangs on them.
  const pressBox = (el) => {
    const box = el.closest('[role=group], [role=radiogroup], fieldset')
    if (!box || !(box.closest('form') || box.querySelector('input')) || box.closest('[role=toolbar]') || box.querySelector('[contenteditable=true], textarea, select')) return null
    const all = [...box.querySelectorAll('button')]
    return all.length > 1 && all.length <= 12 && all.every((b) => b.hasAttribute('aria-pressed') && textOf(b)) ? box : null
  }
  const pressed = (el) => el.getAttribute('aria-pressed') === 'true'
  const isPress = (el) => el.tagName === 'BUTTON' && el.hasAttribute('aria-pressed') && !!pressBox(el)
  const kindOf = (el) => (isPress(el) ? 'press' : el.tagName === 'INPUT' ? (el.type || 'text').toLowerCase() : el.tagName.toLowerCase())
  const isCombo = (el) => el.tagName === 'INPUT' && (el.getAttribute('role') === 'combobox' || el.getAttribute('aria-autocomplete') === 'list')
  const usable = (el) => {
    const kind = kindOf(el)
    // The buttons stand for the input behind them.
    if (kind === 'checkbox' && el.parentElement.querySelector('button[aria-pressed]') && pressBox(el)) return false
    if (skipped.has(kind) || el.disabled || el.readOnly && !isCombo(el)) return false
    if (el.closest('header, nav, footer, [aria-hidden=true], [role=search]') && kind !== 'file') return false
    // Pages hide the real file, radio and tick inputs behind styled ones.
    // A site's own CV reader would type over the answers.
    if (kind === 'file') return !el.closest('[class*=autofill i]')
    if (kind === 'radio' || kind === 'checkbox') return shown(el) || [...(el.labels || [])].some(shown)
    return shown(el) && (isCombo(el) || !seeThrough(el))
  }

  // A page that has only just begun to load has no body yet.
  const root = () => document.body || document.documentElement
  // The form to fill: the one with the CV upload, or else the fullest.
  const scope = () => {
    const forms = [...document.querySelectorAll('form')].filter((f) => f.getAttribute('role') !== 'search')
    const size = (f) => [...f.querySelectorAll(CONTROLS)].filter(usable).length
    const best = forms.map((f) => [size(f) + (f.querySelector('input[type=file]') ? 100 : 0), f]).sort((a, b) => b[0] - a[0])[0]
    const all = [...document.querySelectorAll(CONTROLS)].filter(usable).length
    return best && best[0] >= 2 && (best[0] >= 100 || best[0] * 2 >= all) ? best[1] : root()
  }

  const wait = (ms) => new Promise((r) => setTimeout(r, ms))
  const optionsShown = (el) => {
    const list = document.getElementById(el.getAttribute('aria-controls') || el.getAttribute('aria-owns') || '') || document
    return [...list.querySelectorAll('[role=option]')].filter(shown)
  }
  // What has been chosen in a list, which its input itself doesn't hold.
  const chosenIn = (el) => {
    const box = el.closest('[class*=control]')
    return box ? clean([...box.querySelectorAll('[class*=singleValue], [class*=single-value], [class*=multiValue], [class*=multi-value]')].filter((v, _, all) => !all.some((o) => o !== v && o.contains(v))).map(textOf).join(', ')) : ''
  }
  // Enters a field so its page notices. Chrome may refuse the focus to a form
  // shown inside another site, and lists open only once they've heard of it.
  const enter = (el) => {
    let heard = false
    const hear = () => (heard = true)
    el.addEventListener('focusin', hear)
    el.focus()
    el.removeEventListener('focusin', hear)
    if (heard) return
    el.dispatchEvent(new FocusEvent('focus'))
    el.dispatchEvent(new FocusEvent('focusin', { bubbles: true }))
  }
  // Leaves a field so its page notices, and checks it again. A page without the
  // focus never hears of a blur, so its "please select" would stay.
  const leave = (el) => {
    let heard = false
    const hear = () => (heard = true)
    el.addEventListener('focusout', hear)
    el.blur()
    el.removeEventListener('focusout', hear)
    if (heard) return
    el.dispatchEvent(new FocusEvent('blur'))
    el.dispatchEvent(new FocusEvent('focusout', { bubbles: true }))
  }
  const openCombo = async (el) => {
    const box = el.closest('[class*=control]') || el
    enter(el)
    // React opens its lists only once it has noticed the focus.
    await wait(30)
    box.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0 }))
    if (box === el) el.click()
    for (let i = 0; i < 8; i++) {
      await wait(60)
      if (optionsShown(el).length) return optionsShown(el)
      // Greenhouse opens its lists on the way up.
      if (i === 1) box.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, cancelable: true, button: 0 }))
    }
    return []
  }
  const closeCombo = async (el) => {
    el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', keyCode: 27, bubbles: true }))
    // Only looking mustn't make the page complain that it's empty, so no more than it takes.
    el.blur()
    await wait(30)
    // A page without the focus never hears of the blur, so its list stays open.
    if (el.getAttribute('aria-expanded') === 'true') el.dispatchEvent(new FocusEvent('focusout', { bubbles: true }))
  }

  // Quiet, it opens no lists: the user is on the page.
  const fieldsIn = async (form, quiet = false) => {
    const fields = []
    const grouped = new Set()
    const controls = [...form.querySelectorAll(CONTROLS)].filter(usable)
    for (const el of controls) {
      if (grouped.has(el)) continue
      const role = el.getAttribute('role')
      if (isPress(el)) {
        const group = [...pressBox(el).querySelectorAll('button')]
        group.forEach((o) => grouped.add(o))
        const label = groupLabel(group)
        fields.push({ id: tag(el), kind: 'choice', label: tidy(label), hint: '', required: /\*|\(required\)/i.test(label) || starred(headingOf(group)), options: group.map((o) => tidy(textOf(o))), refs: group.map(tag), name: '', value: clean(group.filter(pressed).map(textOf).join(', ')) })
        continue
      }
      let kind = role === 'radio' || role === 'checkbox' ? role : kindOf(el)
      if (kind === 'radio' || kind === 'checkbox') {
        const box = el.closest('fieldset, [role=radiogroup], [role=group]')
        const group = controls.filter((o) => {
          if ((o.getAttribute('role') === kind ? kind : kindOf(o)) !== kind) return false
          if (o === el) return true
          return el.name ? o.name === el.name : box && box.contains(o)
        })
        group.forEach((o) => grouped.add(o))
        if (kind === 'radio' || group.length > 1) {
          const label = groupLabel(group)
          const options = group.map((o) => ({ id: tag(o), text: tidy(ownLabel(o) || clean(o.value)) })).filter((o) => o.text)
          fields.push({ id: options.length ? options[0].id : tag(el), kind: kind === 'radio' ? 'choice' : 'many', label: tidy(label), hint: '', required: group.some((o) => mustFill(o, '')) || /\*|\(required\)/i.test(label) || starred(headingOf(group)), options: options.map((o) => o.text), refs: options.map((o) => o.id), name: el.name || '', value: clean(group.filter((o) => o.checked || o.getAttribute('aria-checked') === 'true').map(ownLabel).join(', ')) })
          continue
        }
        const label = ownLabel(el) || nearby(el)
        fields.push({ id: tag(el), kind: 'tick', label: tidy(label), hint: hintOf(el), required: mustFill(el, label), options: [], refs: [], name: el.name || '', value: el.checked || el.getAttribute('aria-checked') === 'true' ? 'yes' : '' })
        continue
      }
      const label = kind === 'file' ? groupFileLabel(el) : labelOf(el)
      const field = { id: tag(el), kind, label: tidy(label), hint: hintOf(el) || (el.placeholder && el.placeholder !== label ? short(clean(el.placeholder), 120) : ''), required: mustFill(el, label) || [...(el.labels || [])].some(starred) || (kind === 'file' && !!el.closest('[role=group][aria-required=true]')), options: [], refs: [], name: el.name || el.id || '', auto: el.getAttribute('autocomplete') || '', accept: el.accept || '', max: el.maxLength > 0 ? el.maxLength : 0, value: kind === 'file' ? (el.files.length ? 'yes' : '') : clean(el.value) }
      if (kind === 'select') {
        const real = [...el.options].filter((o) => o.value !== '' && !o.disabled && !/^(please )?(select|choose)\b|^-+/i.test(clean(o.text)))
        field.kind = el.multiple ? 'many' : 'choice'
        field.options = real.map((o) => clean(o.text))
        field.value = clean([...el.selectedOptions].map((o) => o.text).join(', '))
        // Without a blank option, the first one is only the browser's default.
        if (!real.some((o) => o.selected) || (el.selectedIndex === 0 && !el.options[0].defaultSelected && !el.dataset.njiaChose)) field.value = ''
      } else if (isCombo(el)) {
        field.kind = 'combo'
        field.value = chosenIn(el) || clean(el.value)
        if (!field.value && !quiet) {
          field.options = (await openCombo(el)).map(textOf).filter(Boolean).slice(0, 300)
          await closeCombo(el)
        }
      } else if (kind === 'textarea') field.kind = 'long'
      else if (kind === 'file') field.kind = 'file'
      else if (!['email', 'tel', 'url', 'number', 'date', 'password'].includes(kind)) field.kind = 'text'
      if (field.options.length > 300) field.options = field.options.slice(0, 300)
      fields.push(field)
    }
    return fields
  }
  // An upload's own label is often just "Attach"; the question is around it.
  const groupFileLabel = (el) => {
    const own = ownLabel(el)
    if (own && !UPLOAD.test(own)) return own
    const box = el.closest('fieldset, [role=group], [class*=field], [class*=upload], li')
    const outer = box && (named(box.getAttribute('aria-labelledby')) || textOf(box.querySelector('legend, label, h2, h3, h4')))
    const name = clean((el.name || el.id || '').replace(/[_\-[\]]+/g, ' '))
    return (outer && !UPLOAD.test(outer) && outer) || nearby(el) || name || own
  }

  const NO_PRESS = /linked ?in|indeed|google|facebook|seek|xing|upload|attach|browse|cancel|back|previous|later|draft|remove|delete|add (another|more)|auto.?fill|parse|sign|log ?in|register|search|subscribe|share|copy|clear|reset|close|cookies?\b|accept all|allow all|reject all|got it|preferences|notify me|newsletter|alerts?\b/i
  const SUBMIT = /^(submit|send|apply|finish|complete|confirm)\b|submit (my |your |the )?(application|form)|send (my |your )?(application|cv)/i
  const NEXT = /^(next|continue|proceed|save (and|&) (continue|next)|review|go to)\b/i
  const buttonText = (b) => clean(b.innerText || b.value || b.getAttribute('aria-label'))
  // Cookie banners sit on top of the page, and their buttons aren't the form's.
  const inBanner = (b) => {
    const box = b.closest('[id*=cookie i], [class*=cookie i], [id*=consent i], [class*=consent i], [id*=onetrust i]')
    return !!box && ![...box.querySelectorAll(CONTROLS)].some((el) => ['text', 'email', 'file'].includes(kindOf(el)))
  }
  const holdsFields = (form) => !!form && [...form.querySelectorAll(CONTROLS)].some(usable)
  // "Apply" on an advert opens the form; only inside one does it send it.
  const sends = (b) => SUBMIT.test(buttonText(b)) && (!/^apply\b/i.test(buttonText(b)) || holdsFields(b.closest('form')) || !!document.querySelector('input[type=file]'))
  const buttonsIn = (form) => {
    const all = [...form.querySelectorAll('button, input[type=submit], input[type=button], [role=button]')].filter((b) => shown(b) && !b.closest('header, nav, footer') && !inBanner(b) && !isPress(b))
    const ok = all.filter((b) => !NO_PRESS.test(buttonText(b)))
    const onward = ok.filter((b) => NEXT.test(buttonText(b))).pop()
    const send = ok.filter(sends).pop() || (onward ? null : ok.filter((b) => b.type === 'submit' && holdsFields(b.form)).pop())
    return { next: onward ? tag(onward) : '', submit: send ? tag(send) : '', submitText: send ? buttonText(send) : '' }
  }

  const buttonsFor = (form) => {
    const b = buttonsIn(form)
    return form === root() || b.submit || b.next ? b : buttonsIn(root())
  }

  const APPLY = /^(apply|apply (now|here|online|today|directly)|apply (for|to) (this|the) (job|role|position|vacancy)|click here to apply|start (your |my )?application|i['’]?m interested|begin application|go to application)\b.{0,25}$/i
  const applyLinks = () =>
    [...document.querySelectorAll('a[href], button, [role=button]')]
      .filter((a) => shown(a) && APPLY.test(buttonText(a)) && !a.closest('form input'))
      .slice(0, 8)
      .map((a) => ({ id: tag(a), text: buttonText(a), href: a.tagName === 'A' ? a.href : '' }))

  const ATS = /greenhouse\.io|lever\.co|ashbyhq|workable|smartrecruiters|recruitee|breezy|bamboohr|teamtailor|personio|zohorecruit|freshteam|jotform|typeform|forms\.office|docs\.google\.com\/forms/i
  const formFrames = () => [...document.querySelectorAll('iframe')].filter((f) => shown(f) && f.src && ATS.test(f.src)).map((f) => f.src)

  // Checks that a person is there are for a person to pass.
  const captcha = () => {
    const frames = [...document.querySelectorAll('iframe')].filter((f) => /recaptcha|hcaptcha|turnstile|challenges\.cloudflare|arkoselabs|funcaptcha|captcha-delivery|geetest/i.test(f.src || ''))
    if (frames.some((f) => shown(f) && !f.closest('.grecaptcha-badge') && f.getBoundingClientRect().height > 40)) return true
    const boxes = [...document.querySelectorAll('.g-recaptcha, .h-captcha, .cf-turnstile, #captcha, input[name*=captcha i]:not([type=hidden])')]
    if (boxes.some((b) => b.dataset.size !== 'invisible' && shown(b))) return true
    return /^(just a moment|attention required|access denied|are you a robot|verify you are human)/i.test(document.title)
  }

  const problems = (form) => {
    // What the site itself says comes first.
    const found = []
    for (const el of document.querySelectorAll('[role=alert], .error, .errors, .field-error, .error-message, .invalid-feedback, .help-block.error, .form-error')) {
      const t = textOf(el)
      if (t && t.length < 200 && shown(el)) found.push(t)
    }
    for (const el of form.querySelectorAll(CONTROLS)) {
      const bad = el.getAttribute('aria-invalid') === 'true' || (el.willValidate && !el.validity.valid && !skipped.has(kindOf(el)))
      if (bad && usable(el)) found.push(tidy(labelOf(el)) + (el.validationMessage ? `: ${clean(el.validationMessage)}` : ''))
    }
    return [...new Set(found)].slice(0, 6)
  }

  const read = async () => {
    const form = scope()
    const fields = await fieldsIn(form)
    const b = buttonsFor(form)
    return {
      url: location.href,
      title: clean(document.title),
      heading: short(textOf(document.querySelector('h1, h2'))),
      text: short(seenText(), 6000),
      fields,
      next: b.next,
      submit: b.submit,
      links: applyLinks(),
      frames: formFrames(),
      captcha: captcha(),
      password: [...document.querySelectorAll('input[type=password]')].some(shown),
      problems: problems(form),
    }
  }

  // What's in the form as it's sent. Quiet reading never waits, so it's done
  // before the page's own code clears anything.
  const given = async () =>
    (await fieldsIn(scope(), true)).filter((f) => f.value && !['file', 'password'].includes(f.kind)).map(({ label, kind, value }) => ({ label, kind, value: value.slice(0, 5000) }))

  const type = (el, value) => {
    const proto = el.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : el.tagName === 'SELECT' ? HTMLSelectElement.prototype : HTMLInputElement.prototype
    enter(el)
    // React keeps its own copy of the value, so go through the native setter.
    Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, value)
    el.dispatchEvent(new Event('input', { bubbles: true }))
    el.dispatchEvent(new Event('change', { bubbles: true }))
  }
  const put = (el, value) => {
    type(el, value)
    leave(el)
  }
  const same = (a, b) => clean(a).toLowerCase() === clean(b).toLowerCase()
  const tick = (el, on = true) => {
    const is = () => (el.tagName === 'INPUT' ? el.checked : el.getAttribute('aria-checked') === 'true')
    if (is() === on) return true
    el.click()
    if (is() !== on && el.labels && el.labels[0]) el.labels[0].click()
    return is() === on
  }

  // Fills each field, then says which ones didn't take.
  const fill = async (answers) => {
    const failed = []
    for (const a of answers) {
      const el = find(a.id)
      let ok = false
      try {
        if (!el) ok = false
        else if (a.file) {
          const bytes = Uint8Array.from(atob(a.file.data), (c) => c.charCodeAt(0))
          // Some pages upload it at once and swap the input for its name.
          const named = () => document.body.innerText.toLowerCase().includes(a.file.name.slice(0, 12).toLowerCase())
          const took = () => !el.isConnected || named() || (shown(el) && el.files.length > 0)
          // A page that's still starting up can miss it the first time.
          for (let n = 0; n < 2 && !ok; n++) {
            const box = new DataTransfer()
            box.items.add(new File([bytes], a.file.name, { type: a.file.mime }))
            el.files = box.files
            el.dispatchEvent(new Event('input', { bubbles: true }))
            el.dispatchEvent(new Event('change', { bubbles: true }))
            await wait(400)
            for (let i = 0; i < 20 && !took(); i++) await wait(100)
            ok = took()
          }
        } else if (a.kind === 'choice' && el.tagName === 'SELECT') {
          const option = [...el.options].find((o) => same(o.text, a.value))
          if (option) {
            el.dataset.njiaChose = '1'
            put(el, option.value)
          }
          ok = !!option && el.value === option.value
        } else if (a.kind === 'choice') {
          const at = find(a.ref)
          if (at && isPress(at)) {
            // Pressing it again would take the answer back.
            if (!pressed(at)) at.click()
            for (let i = 0; i < 10 && !pressed(at); i++) await wait(50)
            ok = pressed(at)
          } else ok = !!at && tick(at)
        } else if (a.kind === 'tick') ok = tick(el)
        else if (a.kind === 'combo') {
          let options = await openCombo(el)
          let match = options.find((o) => same(textOf(o), a.value))
          if (!match) {
            // Leaving it now would clear what was typed and close the list.
            type(el, a.value)
            for (let i = 0; i < 25 && !match; i++) {
              await wait(100)
              options = optionsShown(el)
              match = options.find((o) => same(textOf(o), a.value)) || (a.loose && options.find((o) => textOf(o).toLowerCase().startsWith(a.value.toLowerCase())))
            }
          }
          if (match) {
            const typed = clean(el.value)
            const text = textOf(match)
            match.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
            match.click()
            const took = () => !!chosenIn(el) || (!!clean(el.value) && (same(el.value, text) || clean(el.value) !== typed))
            for (let i = 0; i < 12 && !took(); i++) await wait(50)
            ok = took()
            // The page checks the field as it's left, so let the choice settle first.
            await wait(30)
            if (ok) leave(el)
            else await closeCombo(el)
          } else await closeCombo(el)
        } else {
          put(el, a.value)
          ok = clean(el.value) !== ''
        }
      } catch {
        ok = false
      }
      if (!ok) failed.push(a.id)
    }
    return failed
  }

  const press = (id) => {
    const el = find(id)
    if (!el) return false
    el.removeAttribute('target')
    el.scrollIntoView({ block: 'center' })
    el.click()
    return true
  }

  // Whether a field the user was asked to answer still has nothing in it.
  const blank = (id) => {
    const el = find(id)
    if (!el) return false
    const kind = kindOf(el)
    if (kind === 'press') return ![...pressBox(el).querySelectorAll('button')].some(pressed)
    if (kind === 'radio' || kind === 'checkbox') return !(el.checked || (el.name && [...document.getElementsByName(el.name)].some((o) => o.checked)))
    if (el.getAttribute('aria-checked') !== null) return el.getAttribute('aria-checked') !== 'true'
    if (kind === 'file') return el.files.length === 0
    return !clean(el.value) && !(isCombo(el) && chosenIn(el))
  }

  // What the page says now. It opens and focuses nothing, so it's safe while
  // the user is typing.
  const look = (ids = []) => {
    const form = scope()
    const controls = [...form.querySelectorAll(CONTROLS)].filter(usable)
    const b = buttonsFor(form)
    return {
      // Without a button to go on with, it's no form to fill in.
      goes: !!(b.next || b.submit),
      url: location.href,
      text: short(seenText(), 20000),
      about: clean(`${document.title} ${textOf(document.querySelector('h1, h2'))}`),
      captcha: captcha(),
      password: [...document.querySelectorAll('input[type=password]')].some(shown),
      problems: problems(form),
      controls: controls.length,
      labels: controls.map((el) => (kindOf(el) === 'email' ? 'email ' : '') + labelOf(el)),
      file: controls.some((el) => kindOf(el) === 'file'),
      blank: ids.filter(blank).length,
      touched: globalThis.njiaTouch.at,
      typing: !!document.activeElement && document.activeElement.matches('input, select, textarea'),
    }
  }

  return { read, look, fill, press, given }
})()
