// Usage: node shot.js page.html out.png
const { chromium } = require('playwright');
(async () => {
  const b = await chromium.launch();
  const p = await b.newPage({ deviceScaleFactor: 2 });
  await p.goto('file://' + process.argv[2]);
  await (await p.$('#t')).screenshot({ path: process.argv[3] });
  await b.close();
})();
