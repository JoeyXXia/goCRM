async (page) => {
  const fixture = /* DAY10_FIXTURE */ null
  const base = new URL('/', page.url()).href
  const check = (condition, message) => { if (!condition) throw new Error(message) }
  const login = async (token, path = '') => {
    await page.goto(base)
    await page.evaluate(token => { localStorage.setItem('token', token); sessionStorage.clear() }, token)
    await page.goto('about:blank'); await page.goto(base + '#/dealflow' + path)
  }
  try {
    await login(fixture.token)
    check(await page.evaluate(async () => {
      if (!document.querySelector('#gva-svg-sprite symbol#lock path')) return false
      const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
      const use = document.createElementNS('http://www.w3.org/2000/svg', 'use')
      use.setAttribute('href', '#lock'); svg.append(use); document.body.append(svg)
      await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
      const bounds = use.getBBox(); svg.remove(); return bounds.width > 0 && bounds.height > 0
    }), 'local SVG sprite is missing or cannot render')
    await page.getByText('当前角色：销售').waitFor()
    await page.getByRole('link', { name: '客户', exact: true }).click()
    const form = page.getByRole('form', { name: '新增客户' })
    await form.getByLabel('客户名称', { exact: true }).fill('Day12 商机客户')
    const created = page.waitForResponse(r => r.url().endsWith('/dealflow/customers') && r.request().method() === 'POST')
    await form.getByRole('button', { name: '创建客户' }).click()
    const customer = (await (await created).json()).data
    await page.getByRole('heading', { name: 'Day12 商机客户', exact: true }).waitFor()
    const opportunity = page.getByRole('form', { name: '新增商机' })
    await opportunity.getByLabel('商机名称', { exact: true }).fill('设备订单机会')
    await opportunity.getByLabel('预计金额（元）', { exact: true }).fill('9999999999.99')
    await opportunity.getByLabel('预计关闭日', { exact: true }).fill('2027-01-31')
    const create = page.waitForResponse(r => r.url().endsWith('/opportunities') && r.request().method() === 'POST')
    await opportunity.getByRole('button', { name: '创建商机' }).click()
    const op = (await (await create).json()).data
    check(op.amountCents === '999999999999' && op.stage === 'qualified' && op.version === '1', 'amount or initial state differs')
    await page.getByRole('cell', { name: '9999999999.99', exact: true }).waitFor()
    const row = page.getByRole('row').filter({ hasText: '设备订单机会' })
    const change = page.getByRole('form', { name: '商机阶段变更' })
    for (const stage of ['proposal', 'negotiation', 'won']) {
      await row.getByRole('button', { name: '变更阶段', exact: true }).click()
      await change.getByLabel('目标阶段').selectOption(stage)
      if (stage === 'won') await change.getByLabel('变更原因（赢单/输单必填）').fill('客户确认方案')
      const transition = page.waitForResponse(r => r.url().endsWith('/transition') && r.request().method() === 'POST')
      await change.getByRole('button', { name: '保存阶段', exact: true }).click()
      check((await transition).status() === 200, 'transition failed')
      await row.getByRole('cell', { name: ({ proposal: '方案沟通', negotiation: '商务洽谈', won: '赢单' })[stage], exact: true }).waitFor()
    }
    check(await row.getByRole('button', { name: '变更阶段', exact: true }).count() === 0, 'terminal opportunity remains editable')
    await row.getByRole('button', { name: '阶段历史', exact: true }).click()
    await page.getByText('版本 4', { exact: false }).waitFor()
    await page.getByRole('form', { name: '商机筛选' }).getByLabel('阶段筛选').selectOption('lost')
    await page.getByRole('button', { name: '查询商机', exact: true }).click()
    await page.getByText('当前筛选下暂无商机', { exact: true }).waitFor()
    await page.getByLabel('阶段筛选').selectOption('won')
    await page.getByRole('button', { name: '查询商机', exact: true }).click()
    await row.getByRole('cell', { name: '赢单', exact: true }).waitFor()
    await page.screenshot({ path: 'output/day12-opportunity.png', fullPage: true })
    await login(fixture.adminToken, '/customers/' + customer.id)
    const transfer = page.getByRole('form', { name: '转移负责人' })
    await transfer.getByLabel('新负责人').selectOption(String(fixture.targetUserID))
    await transfer.getByRole('button', { name: '确认转移', exact: true }).click()
    await page.getByRole('dialog').getByRole('button', { name: /确定|Confirm|OK/ }).click()
    await page.getByText('负责人 销售乙 · 部门 转移目标团队', { exact: true }).waitFor()
    await login(fixture.token, '/customers/' + customer.id)
    await page.getByText('客户不存在、无权访问或暂时无法加载。').waitFor()
    await page.getByText('确定', { exact: true }).click()
    await login(fixture.newOwnerToken, '/customers/' + customer.id)
    await row.getByRole('cell', { name: '赢单', exact: true }).waitFor()
    await row.getByRole('button', { name: '阶段历史', exact: true }).click()
    await page.getByText('版本 4', { exact: false }).waitFor()
    await page.getByRole('form', { name: '新增商机' }).waitFor()
    await login(fixture.token)
    await page.getByLabel('当前企业').selectOption(String(fixture.tenantB))
    await page.getByText('当前角色：财务').waitFor()
    await page.getByRole('link', { name: '客户', exact: true }).click()
    await page.getByRole('link', { name: '企业 B 客户', exact: true }).click()
    await page.getByRole('heading', { name: '商机管道', exact: true }).waitFor()
    check(await page.getByRole('form', { name: '新增商机' }).count() === 0, 'finance can create opportunities')
    return 'Passed Day12: exact money, forward stages, terminal history, filters, transfer inheritance and read-only UI'
  } finally {
    await page.request.post('http://127.0.0.1:8888/__day10/stop?key=' + encodeURIComponent(fixture.stopKey))
  }
}
