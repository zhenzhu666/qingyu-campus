<script setup lang="ts">
import ApplicationRecords from './ApplicationRecords.vue'
</script>
<template>
  <ApplicationRecords>
    <template #heading
      ><h1>我的投递</h1>
      <p>查看投递进度，回顾当时发送的简历和岗位要求。</p></template
    >
    <template #empty
      ><h2>还没有投递记录</h2>
      <p>找到心仪的岗位后，用已确认的简历投递。</p>
      <RouterLink class="primary" to="/jobs">浏览校园岗位</RouterLink></template
    >
    <template #summary="{ row }"
      ><strong>{{ row.title }}</strong
      ><span>{{ row.city }} · {{ row.name }} · {{ row.filename }}</span></template
    >
  </ApplicationRecords>
</template>
