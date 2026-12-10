import sys,json; sys.argv=['x']
exec(open(__import__('os').path.join(__import__('os').path.dirname(__file__), 'client.py')).read())
o=S('owner','Amani-try-2026')
bid=json.load(open('/tmp/rehearsal-last.json'))['id']
c,a=o.call('POST','/legacy/batches/'+bid+'/apply',{}); print('apply',c,a.get('status'))
c,r=o.call('GET','/legacy/reconcile'); print(json.dumps(r,ensure_ascii=False)[:1500])
