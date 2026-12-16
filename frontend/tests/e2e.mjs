import {chromium} from 'playwright-core';
import {strict as assert} from 'node:assert';
import {readFile} from 'node:fs/promises';

const browser=await chromium.launch({headless:true,executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',args:['--no-sandbox']});
try{
 const a=await browser.newPage(),b=await browser.newPage();
 await Promise.all([a.goto('http://localhost:5173'),b.goto('http://localhost:5173')]);
 const code=(await a.locator('#code').textContent()).trim();
 assert.match(code,/^\d{6}$/);
 await b.locator('#join-code').fill(code);
 await b.locator('#join-form button[type=submit]').click();
 await a.locator('#request').waitFor({state:'visible'});
 await a.locator('#accept').click();
 await Promise.all([a.locator('#status').getByText('Connected').waitFor({timeout:20000}),b.locator('#status').getByText('Connected').waitFor({timeout:20000})]);
 await a.locator('#text').fill('Hello from A 🌍');
 await a.locator('#text-form button[type=submit]').click();
 await b.locator('#items').getByText('Hello from A 🌍').waitFor();
 await b.locator('#text').fill('Hello from B');
 await b.locator('#text-form button[type=submit]').click();
 await a.locator('#items').getByText('Hello from B').waitFor();
 await a.locator('#files').setInputFiles({name:'hello.txt',mimeType:'text/plain',buffer:Buffer.from('Original file bytes')});
 await b.locator('#items').getByText('hello.txt').waitFor();
 await b.locator('#items').getByText('Accept').click();
 const downloadPromise=b.waitForEvent('download');
 await b.locator('#items').getByText('Download file').click();
 const download=await downloadPromise;
 assert.equal(download.suggestedFilename(),'hello.txt');
 assert.equal((await readFile(await download.path())).toString(),'Original file bytes');
 await b.locator('#files').setInputFiles({name:'reply.txt',mimeType:'text/plain',buffer:Buffer.from('Return file bytes')});
 await a.locator('#items').getByText('reply.txt').waitFor();
 await a.locator('#items').getByText('Accept').click();
 const returnPromise=a.waitForEvent('download');
 await a.locator('#items').getByText('Download file').click();
 const returned=await returnPromise;
 assert.equal((await readFile(await returned.path())).toString(),'Return file bytes');
 await Promise.all([a.close(),b.close()]);
 console.log('Two-browser pairing, bidirectional text, and bidirectional file delivery passed');
}finally{await browser.close()}
