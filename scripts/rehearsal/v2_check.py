import sys; sys.argv=['x']
exec(open(__import__('os').path.join(__import__('os').path.dirname(__file__), 'client.py')).read())
import urllib.request, uuid, json
o=S('owner','Amani-try-2026')
data=open('/tmp/rehearsal-export.zip','rb').read(); b='----b'+uuid.uuid4().hex
body=(f'--{b}\r\nContent-Disposition: form-data; name="files"; filename="export.zip"\r\nContent-Type: application/zip\r\n\r\n').encode()+data+f'\r\n--{b}--\r\n'.encode()
req=urllib.request.Request(BASE+'/legacy/check',method='POST',data=body,headers={'X-Requested-With':'alamani-web','Content-Type':'multipart/form-data; boundary='+b,'X-Real-IP':o.ip})
res=json.loads(o.op.open(req).read())
json.dump(res,open('/tmp/rehearsal-last.json','w'),ensure_ascii=False)
for f in res['files']:
  if f['rows']: print(f"{f['file']:32} rows={f['rows']:4} new={f['create']:3} link={f['link']:3} same={f['same']:3} arch={f['archive']:3} err={f['errors']:3} warn={f['warnings']:3}")
print('ID',res['id'],'blocked',res['blocked'])
c,iss=o.call('GET','/legacy/batches/'+res['id'])
req=urllib.request.Request(BASE+'/legacy/batches/'+res['id']+'/issues.csv',headers={'X-Requested-With':'alamani-web','X-Real-IP':o.ip})
open('/tmp/rehearsal-issues.csv','wb').write(o.op.open(req).read())
