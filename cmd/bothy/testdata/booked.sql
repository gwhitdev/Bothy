create view booked as
select name, leaves from trips
where leaves > date('now')
