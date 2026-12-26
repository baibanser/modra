// 前台极简交互：仅做搜索框防空格提交（无构建依赖）。
(function () {
  'use strict'
  document.querySelectorAll('form[role="search"]').forEach(function (form) {
    form.addEventListener('submit', function (e) {
      var input = form.querySelector('input[name="q"]')
      if (input && !input.value.trim()) {
        e.preventDefault()
        input.focus()
      }
    })
  })
})()
