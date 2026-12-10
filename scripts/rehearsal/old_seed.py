# بيانات تجريبية (وهمية — لتجربة النقل محلياً بس) بالنظام القديم: موظفين، زبائن، حجوزات بكل الحالات، كادر، تقارير، فواتير ليدر، شكاوى، مشاريع ودفعاتها، مصاريف، إجازات، حضور.
import random, datetime as dt
random.seed(7)
def q(s): return "NULL" if s is None else "'" + str(s).replace("'", "''") + "'"
first=['حسن','علي','مصطفى','حيدر','أحمد','كرار','سجاد','عباس','مرتضى','يوسف','زينب','مريم']
fathers=['جاسم','كاظم','عبد الله','محمد','صالح','عادل','ناصر','فاضل','رحيم','سامي','حسين','هادي']
roles=['TECHNICIAN','TECHNICIAN','TECHNICIAN','TECHNICIAN','TECHNICIAN','TECHNICIAN','SALES','HR_COORDINATOR','FINANCE','PROJECT_MANAGER','QUALITY_ENGINEER','MONITOR']
units=['ops.staff']*6+['ops.bookings','ops.bookings','admin.accounts','eng.projects','quality.followup','admin.monitoring']
out=[]
now=dt.datetime(2026,12,9,12,0)
E=[]
for i in range(12):
    eid=f'demo-e{i+1}'; E.append(eid)
    name=f'{first[i]} {fathers[i]} {fathers[(i+3)%12]}'
    leader='true' if i in (0,1) else 'false'
    out.append(f'''INSERT INTO "Employee"(id,name,username,phone,salary,role,status,shift,"isLeader","hireDate","jobTitle") VALUES ({q(eid)},{q(name)},{q('demo.u'+str(i+1))},{q('0780%07d'%(1000+i))},{600000+i*25000},'{roles[i]}','ACTIVE','MORNING',{leader},'2025-0{1+i%9}-01',{q('فني' if roles[i]=='TECHNICIAN' else 'موظف')}) ON CONFLICT DO NOTHING;''')
    div=units[i].split('.')[0]
    out.append(f'''INSERT INTO "OrgAssignment"(id,"employeeId","divisionId","unitId",position) VALUES ({q('demo-as'+str(i+1))},{q(eid)},{q(div)},{q(units[i])},'MEMBER') ON CONFLICT DO NOTHING;''')
C=[]
names=['مطعم','صيدلية','مدرسة','معرض','شركة','مكتب','عيادة','فندق','مخزن','بيت']
for i in range(30):
    cid=f'demo-c{i+1}'; C.append(cid)
    nm=f'{names[i%10]} {first[(i*5)%12]} {fathers[(i*7)%12]} {fathers[(i+2)%12]} {fathers[(i+5)%12]}' if i%10==9 else f'{names[i%10]} النموذج {i+1}'
    out.append(f'''INSERT INTO "Customer"(id,name,phone,location,"createdAt") VALUES ({q(cid)},{q(nm)},{q('0770%07d'%(2000+i))},{q('كربلاء — حي '+str(i+1))},{q(now-dt.timedelta(days=200-i*5))}) ON CONFLICT DO NOTHING;''')
svcs=['78daacd2-2e96-4f5c-8098-f2cb9904e931','39cd1f4b-fadf-4664-a97b-7384f9fb145a','da6c0aba-45a9-4a49-894e-0d453e1731a1']
sts=['PENDING']*6+['CONFIRMED']*8+['IN_PROGRESS']*3+['COMPLETED']*18+['CANCELLED']*3+['WAITING']*2
for i,st in enumerate(sts):
    bid=f'demo-b{i+1}'; c=C[i%30]
    created=now-dt.timedelta(days=60-i)
    sched=created+dt.timedelta(days=2,hours=random.randint(0,6))
    comp=q(sched+dt.timedelta(hours=3)) if st=='COMPLETED' else 'NULL'
    price=random.choice([150000,250000,400000,650000,900000])
    extra=''
    if st=='CANCELLED': extra=f',"cancelledAt","cancelReason"'; ev=f",{q(created+dt.timedelta(days=1))},'الزبون ألغى'"
    else: ev=''
    out.append(f'''INSERT INTO "Booking"(id,code,"customerId","serviceId",status,"bookingType","scheduledAt","completedAt","quotedPrice","amountCollected",address,"deviceCount","createdAt","createdById"{extra}) VALUES ({q(bid)},{q('BK-D%04d'%(i+1))},{q(c)},{q(svcs[i%3])},'{st}','{'MAINTENANCE' if i%5==0 else 'REGULAR'}',{q(sched) if st!='PENDING' else 'NULL'},{comp},{price},{price if st=='COMPLETED' else 0},{q('كربلاء — شارع '+str(i+1))},{1+i%6},{q(created)},'demo-e7'{ev}) ON CONFLICT DO NOTHING;''')
    if st in ('CONFIRMED','IN_PROGRESS','COMPLETED'):
        lead=E[i%2]; tech=E[2+i%4]
        out.append(f'''INSERT INTO "BookingAssignment"(id,"bookingId","employeeId",role) VALUES ({q('demo-ba'+str(i)+'a')},{q(bid)},{q(lead)},'TECH_1'),({q('demo-ba'+str(i)+'b')},{q(bid)},{q(tech)},'TECH_2') ON CONFLICT DO NOTHING;''')
    if st=='IN_PROGRESS':
        out.append(f'''UPDATE "Booking" SET "startedAt"={q(sched)},"arrivedAt"={q(sched)} WHERE id={q(bid)};''')
    if st=='COMPLETED':
        out.append(f'''UPDATE "Booking" SET "startedAt"={q(sched)},"arrivedAt"={q(sched)} WHERE id={q(bid)};''')
        out.append(f'''INSERT INTO "WorkReport"(id,"bookingId","employeeId","workStatus",events,notes,"cleanedSite","gaveInfo","createdAt") VALUES ({q('demo-wr'+str(i))},{q(bid)},{q(E[i%2])},'COMPLETED','تم التنصيب والفحص','الزبون راضي',true,true,{q(sched+dt.timedelta(hours=3))}) ON CONFLICT DO NOTHING;''')
        if i%3!=0:
            out.append(f'''INSERT INTO "LeaderInvoice"(id,"bookingId","employeeId","accountingCode","executionCost","materialsTotal","discountValue","netTotal",status,"auditVerdict","auditedAmount","auditedAt","approvedAt","approvedByEmployeeId","externalInvoiceNumber","externalInvoiceAt","createdAt") VALUES ({q('demo-li'+str(i))},{q(bid)},{q(E[i%2])},{q('AC-D%04d'%i)},{price},0,0,{price},'APPROVED','OK',{price},{q(sched+dt.timedelta(days=1))},{q(sched+dt.timedelta(days=1))},'demo-e9',{q('INV-D%04d'%i)},{q(sched+dt.timedelta(days=1))},{q(sched+dt.timedelta(hours=4))}) ON CONFLICT DO NOTHING;''')
for i in range(6):
    st=['NEW','NEW','IN_PROGRESS','RESOLVED','CLOSED','NEW'][i]
    out.append(f'''INSERT INTO "Complaint"(id,"customerId","bookingId",description,status,"createdByEmployeeId","createdAt") VALUES ({q('demo-cm'+str(i))},{q(C[i])},{q('demo-b'+str(20+i))},{q('الكاميرا تفصل بالليل' if i%2 else 'تأخر الكادر عن الموعد')},'{st}','demo-e11',{q(now-dt.timedelta(days=10-i))}) ON CONFLICT DO NOTHING;''')
for i in range(3):
    pid=f'demo-p{i+1}'
    out.append(f'''INSERT INTO "Project"(id,code,name,phone,location,stage,price,"responsibleEmployeeId","createdByEmployeeId","createdAt","updatedAt") VALUES ({q(pid)},{q('PR-D%03d'%(i+1))},{q(['منظومة كاميرات مدرسة','شبكة شركة نقل','طاقة شمسية فندق'][i])},{q('0770%07d'%(2000+i))},'كربلاء',{q(['1. اتصال بالزبون','4. العقد','6. البدء بالتنفيذ'][i])},{q(['5000000','12000000','28000000'][i])},'demo-e10','demo-e10',{q(now-dt.timedelta(days=40-i*10))},{q(now)}) ON CONFLICT DO NOTHING;''')
    if i>0:
        out.append(f'''INSERT INTO "ProjectPayment"(id,"projectId",amount,"paidAt",method,"createdById","verifiedById","verifiedAt") VALUES ({q('demo-pp'+str(i))},{q(pid)},{[0,4000000,10000000][i]},{q((now-dt.timedelta(days=5)).date())},'CASH','demo-e9','demo-e9',{q(now-dt.timedelta(days=4))}) ON CONFLICT DO NOTHING;''')
for i in range(10):
    out.append(f'''INSERT INTO "Expense"(id,"employeeId",amount,description,status,"createdAt") VALUES ({q('demo-x'+str(i))},{q(E[i%6])},{[5000,10000,15000,25000][i%4]},{q(['بنزين','غداء الكادر','كيبل إضافي','أجرة نقل'][i%4])},'{['APPROVED','PENDING'][i%2]}',{q(now-dt.timedelta(days=i))}) ON CONFLICT DO NOTHING;''')
for i in range(4):
    out.append(f'''INSERT INTO "LeaveRequest"(id,"employeeId","startDate","endDate",reason,route,status,"createdAt") VALUES ({q('demo-lv'+str(i))},{q(E[i+2])},{q((now+dt.timedelta(days=3+i)).date())},{q((now+dt.timedelta(days=4+i)).date())},'ظرف عائلي','MANAGER',{q(['PENDING','APPROVED','PENDING','REJECTED'][i])},{q(now-dt.timedelta(days=1))}) ON CONFLICT DO NOTHING;''')
for i in range(9):
    out.append(f'''INSERT INTO "Attendance"(id,"employeeId","checkIn",date) VALUES ({q('demo-at'+str(i))},{q(E[i])},{q(now.replace(hour=5,minute=50+i))},{q(now.replace(hour=0,minute=0))}) ON CONFLICT DO NOTHING;''')
open('/tmp/old_seed.sql','w').write('BEGIN;\n'+'\n'.join(out)+'\nCOMMIT;\n')
print(len(out))
