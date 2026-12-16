export class IncomingPopup {
  constructor() {
    this.queue = [];
    this.current = null;
    this.dialog = document.createElement('dialog');
    this.dialog.className = 'incoming-dialog';
    this.dialog.id = 'incoming-dialog';
    this.dialog.innerHTML = '<div class="incoming-kind">INCOMING</div><h2 id="incoming-title"></h2><p id="incoming-description"></p><pre id="incoming-preview" class="hidden"></pre><div id="incoming-actions" class="button-row"></div>';
    this.dialog.setAttribute('aria-labelledby', 'incoming-title');
    this.dialog.setAttribute('aria-describedby', 'incoming-description');
    this.dialog.addEventListener('cancel', event => {
      event.preventDefault();
      if (this.current) this.choose(this.current.dismissIndex);
    });
    document.body.append(this.dialog);
  }

  show({title, description, preview, actions, dismissIndex = actions.length - 1}) {
    if (this.queue.length >= 10) return false;
    this.queue.push({title, description, preview, actions, dismissIndex});
    this.next();
    return true;
  }

  next() {
    if (this.current || !this.queue.length) return;
    this.current = this.queue.shift();
    const {title, description, preview, actions} = this.current;
    this.dialog.querySelector('#incoming-title').textContent = title;
    this.dialog.querySelector('#incoming-description').textContent = description;
    const previewElement = this.dialog.querySelector('#incoming-preview');
    previewElement.textContent = preview || '';
    previewElement.classList.toggle('hidden', !preview);
    const area = this.dialog.querySelector('#incoming-actions');
    area.replaceChildren();
    actions.forEach((action, index) => {
      const button = document.createElement('button');
      button.type = 'button';
      button.textContent = action.label;
      if (!action.primary) button.className = 'secondary';
      button.addEventListener('click', () => this.choose(index));
      area.append(button);
    });
    this.dialog.showModal();
    area.querySelectorAll('button')[this.current.dismissIndex]?.focus();
  }

  choose(index) {
    const item = this.current;
    if (!item) return;
    this.current = null;
    this.dialog.close();
    item.actions[index]?.onClick?.();
    queueMicrotask(() => this.next());
  }

  clear() {
    this.queue.length = 0;
    this.current = null;
    if (this.dialog.open) this.dialog.close();
  }
}
